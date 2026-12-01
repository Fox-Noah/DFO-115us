using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    // Manifest and archive form a two-file transaction. The append-only report
    // records the old identities and the intended archive before replacement.
    private sealed record PathRepairReady(string Stage, string PvfPath, string ManifestPath,
        string OriginalPvfSha256, string OriginalManifestSha256, string ReplacementPvfSha256,
        long ReplacementPvfSize);

    private static int RepairClientPaths(string[] args)
    {
        if (args.Length == 2 && args[0] == "--resume-manifest")
            return ResumePathRepairManifest(args[1]);
        if (args.Length >= 2 && args[0] == "--prepare")
            return PreparePathRepairPlan(args.Skip(1).ToArray());
        if (args.Length is < 3 or > 4 || (args.Length == 4 && args[3] != "--check"))
            throw new ArgumentException("repair-client-paths <plan.json> <identity-report.jsonl> <script-manifest.tsv> [--check] | --resume-manifest <report.jsonl>");
        bool check = args.Length == 4;
        string pvfPath = Path.GetFullPath(PvfPath);
        string manifestPath = Path.GetFullPath(args[2]);
        string reportPath = Path.GetFullPath(args[1]);
        string skPath = ResolveSkDatPath(pvfPath) ?? throw new InvalidOperationException("an existing live sk.dat is required");
        if (!File.Exists(skPath)) throw new FileNotFoundException("live sk.dat is missing", skPath);
        if (reportPath.Equals(pvfPath, StringComparison.OrdinalIgnoreCase) ||
            reportPath.Equals(manifestPath, StringComparison.OrdinalIgnoreCase) ||
            reportPath.Equals(Path.GetFullPath(skPath), StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("report must be separate from live inputs");

        List<Pvf110PathCorrection> corrections = ReadPathRepairPlan(args[0]);
        string originalPvfSha = Sha256File(pvfPath);
        string manifestSha = Sha256File(manifestPath);
        CheckPathRepairManifestHeader(manifestPath, pvfPath, originalPvfSha);
        using var archive = Open();
        Pvf110Reader original = RequirePvf110(archive).Pvf110!;
        if (!File.ReadAllBytes(skPath).AsSpan().SequenceEqual(original.SkDatBytes))
            throw new InvalidDataException("live sk.dat does not match the opened archive key source");
        Pvf110Rebuilder.ValidatePathCorrections(original, corrections);
        Console.WriteLine($"repair-client-paths preflight entries={corrections.Count} mode={(check ? "check" : "apply")}");
        if (check) return 0;
        if (File.Exists(reportPath)) throw new IOException("identity report already exists: " + reportPath);
        string outputDir = Path.GetFullPath(OutputRoot);
        if (!string.Equals(Path.GetPathRoot(outputDir), Path.GetPathRoot(pvfPath), StringComparison.OrdinalIgnoreCase))
            throw new IOException("CLI output and live PVF must be on the same volume for atomic replacement");
        Directory.CreateDirectory(outputDir);
        string pvfTemp = Path.Combine(outputDir, ".client-path-" + Guid.NewGuid().ToString("N") + ".pvf.tmp");
        bool tempCreated = false, replaced = false, manifestComplete = false;
        try
        {
            using (var report = new FileStream(reportPath, FileMode.CreateNew, FileAccess.Write, FileShare.Read))
            using (var writer = new StreamWriter(report, new UTF8Encoding(false), leaveOpen: true))
            {
                writer.WriteLine(JsonSerializer.Serialize(new { stage = "preflight", schema = "pvf110-path-repair-report-v1", pvfPath, manifestPath, temporaryPath = pvfTemp, originalPvfSha256 = originalPvfSha, originalManifestSha256 = manifestSha, entries = corrections }));
                writer.Flush(); report.Flush(true);
            }
            Console.Error.WriteLine($"repair-client-paths temporary output={pvfTemp}");
            byte[] newSk;
            using (var stream = new FileStream(pvfTemp, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, 1 << 20))
            {
                tempCreated = true;
                (_, newSk) = Pvf110Rebuilder.RebuildToStream(original, stream,
                    _ => throw new InvalidOperationException("path repair must not recompile or read entry bodies"),
                    isEntryModified: _ => false, pathCorrections: corrections);
                stream.Flush(true);
            }
            if (!newSk.AsSpan().SequenceEqual(original.SkDatBytes))
                throw new InvalidOperationException("rebuild requires a different sk.dat; stopped without writing or replacing sk.dat");
            Pvf110Reader rebuilt = Pvf110Reader.OpenFiles(skPath, pvfTemp, ClientExePath);
            VerifyPathRepairTargets(original, rebuilt, corrections);
            string replacementSha = Sha256File(pvfTemp);
            long replacementSize = new FileInfo(pvfTemp).Length;
            var ready = new PathRepairReady("ready", pvfPath, manifestPath, originalPvfSha, manifestSha, replacementSha, replacementSize);
            AppendPathRepairReport(reportPath, ready);
            // Refuse to replace if any live input or the manifest changed after preflight.
            if (!string.Equals(Sha256File(pvfPath), originalPvfSha, StringComparison.OrdinalIgnoreCase) ||
                !string.Equals(Sha256File(manifestPath), manifestSha, StringComparison.OrdinalIgnoreCase) ||
                !File.ReadAllBytes(skPath).AsSpan().SequenceEqual(original.SkDatBytes))
                throw new IOException("live PVF, manifest or sk.dat changed after preflight; no replacement performed");
            File.Replace(pvfTemp, pvfPath, null, ignoreMetadataErrors: true);
            tempCreated = false; replaced = true;
            AppendPathRepairReport(reportPath, new { stage = "pvf_replaced" });
            UpdatePathRepairManifest(ready);
            manifestComplete = true;
            AppendPathRepairReport(reportPath, new { stage = "complete" });
            Console.WriteLine($"repair-client-paths complete entries={corrections.Count} report={reportPath}; sk.dat unchanged");
            return 0;
        }
        catch (Exception ex)
        {
            if (replaced && !manifestComplete)
                Console.Error.WriteLine($"PVF replacement succeeded but manifest completion is uncertain: {ex.Message}. Inspect the manifest identity; if it still has the preflight identity, use repair-client-paths --resume-manifest {reportPath}");
            else if (manifestComplete)
                Console.Error.WriteLine($"PVF and manifest were replaced, but report finalization failed: {ex.Message}; inspect report {reportPath}");
            throw;
        }
        finally
        {
            if (tempCreated)
                try { File.Delete(pvfTemp); }
                catch (Exception ex) when (ex is IOException or UnauthorizedAccessException)
                { Console.Error.WriteLine($"failed to delete this invocation's temporary PVF {pvfTemp}: {ex.Message}"); }
        }
    }

    // Emit a bounded, exact-path plan to stdout only; no entry body is read.
    private static int PreparePathRepairPlan(string[] paths)
    {
        if (paths.Length is < 1 or > 4096 || paths.Distinct(StringComparer.Ordinal).Count() != paths.Length ||
            paths.Any(p => p.Any(c => c < 0x20 || c > 0x7e)))
            throw new ArgumentException("--prepare requires 1 to 4096 distinct ASCII paths with exact archive casing");
        using var archive = Open();
        Pvf110Reader reader = RequirePvf110(archive).Pvf110!;
        var wanted = new HashSet<string>(paths, StringComparer.Ordinal);
        var found = new Dictionary<string, Pvf110Entry>(StringComparer.Ordinal);
        foreach (Pvf110Entry entry in reader.Entries)
        {
            string path = reader.FilePath(entry);
            if (!wanted.Contains(path)) continue;
            if (!found.TryAdd(path, entry)) throw new InvalidDataException("duplicate exact file-table path: " + path);
        }
        if (found.Count != paths.Length)
            throw new InvalidDataException("exact archive paths not found: " + string.Join(", ", paths.Where(p => !found.ContainsKey(p))));
        var entries = paths.Select(p =>
        {
            Pvf110Entry e = found[p];
            return new { entryIndex = e.Index, expectedNameOffset = e.NameOffset, expectedPathOffset = e.PathOffset,
                expectedChunkIndex = e.ChunkIndex, expectedDataOffset = e.DataOffset, expectedDataSize = e.DataSize,
                expectedDataType = e.DataType, expectedPath = p, normalizedPath = p.Replace('\\', '/').ToLowerInvariant() };
        }).ToArray();
        Console.WriteLine(JsonSerializer.Serialize(new { schema = "pvf110-path-repair-v1", entries }));
        return 0;
    }

    private static List<Pvf110PathCorrection> ReadPathRepairPlan(string path)
    {
        using JsonDocument document = JsonDocument.Parse(File.ReadAllText(path, Encoding.UTF8));
        JsonElement root = document.RootElement;
        RequirePathRepairProperties(root, "schema", "entries");
        if (root.GetProperty("schema").GetString() != "pvf110-path-repair-v1")
            throw new InvalidDataException("invalid path repair schema");
        JsonElement entries = root.GetProperty("entries");
        if (entries.ValueKind != JsonValueKind.Array || entries.GetArrayLength() is < 1 or > 4096)
            throw new InvalidDataException("path repair requires 1 to 4096 explicit entries");
        var result = new List<Pvf110PathCorrection>();
        foreach (JsonElement e in entries.EnumerateArray())
        {
            RequirePathRepairProperties(e, "entryIndex", "expectedNameOffset", "expectedPathOffset", "expectedChunkIndex", "expectedDataOffset", "expectedDataSize", "expectedDataType", "expectedPath", "normalizedPath");
            result.Add(new Pvf110PathCorrection(e.GetProperty("entryIndex").GetInt32(), e.GetProperty("expectedNameOffset").GetInt32(),
                e.GetProperty("expectedPathOffset").GetInt32(), e.GetProperty("expectedChunkIndex").GetInt32(),
                e.GetProperty("expectedDataOffset").GetInt32(), e.GetProperty("expectedDataSize").GetInt32(),
                e.GetProperty("expectedDataType").GetInt32(), e.GetProperty("expectedPath").GetString() ?? throw new InvalidDataException("missing expectedPath"),
                e.GetProperty("normalizedPath").GetString() ?? throw new InvalidDataException("missing normalizedPath")));
        }
        return result;
    }

    private static void RequirePathRepairProperties(JsonElement value, params string[] names)
    {
        if (value.ValueKind != JsonValueKind.Object) throw new InvalidDataException("expected JSON object");
        var expected = new HashSet<string>(names, StringComparer.Ordinal);
        foreach (JsonProperty p in value.EnumerateObject())
            if (!expected.Remove(p.Name)) throw new InvalidDataException("unknown or repeated property: " + p.Name);
        if (expected.Count != 0) throw new InvalidDataException("missing required properties: " + string.Join(", ", expected));
    }

    private static void VerifyPathRepairTargets(Pvf110Reader oldReader, Pvf110Reader rebuilt, IReadOnlyList<Pvf110PathCorrection> corrections)
    {
        if (oldReader.Entries.Count != rebuilt.Entries.Count || oldReader.Groups.Count != rebuilt.Groups.Count)
            throw new InvalidDataException("rebuilt archive changed entry or group count");
        byte[] hash = Pvf110HashTable.Decrypt(rebuilt.HashEncrypted);
        int pc = Pvf110HashTable.ReadPairCount(hash), nc = Pvf110HashTable.ReadUniqueCount(hash);
        int tail = checked(8 + pc * 8);
        if (nc < 0 || (long)tail + (long)nc * 4 > hash.Length) throw new InvalidDataException("invalid rebuilt HASH tail");
        uint Find(string wanted)
        {
            int lo = 0, hi = nc;
            while (lo < hi)
            {
                int mid = lo + (hi - lo) / 2;
                uint magic = BitConverter.ToUInt32(hash, tail + mid * 4);
                if (string.CompareOrdinal(rebuilt.ResolveName(unchecked((int)magic)), wanted) < 0) lo = mid + 1; else hi = mid;
            }
            if (lo == nc) throw new InvalidDataException("rebuilt client name missing: " + wanted);
            uint found = BitConverter.ToUInt32(hash, tail + lo * 4);
            if (!string.Equals(rebuilt.ResolveName(unchecked((int)found)), wanted, StringComparison.Ordinal))
                throw new InvalidDataException("rebuilt client name unreachable: " + wanted);
            return found;
        }
        var wantedPairs = new Dictionary<ulong, int>();
        foreach (Pvf110PathCorrection c in corrections)
        {
            Pvf110Entry before = oldReader.Entries[c.EntryIndex], after = rebuilt.Entries[c.EntryIndex];
            if (!string.Equals(rebuilt.FilePath(after), c.NormalizedPath, StringComparison.Ordinal) ||
                after.ChunkIndex != before.ChunkIndex || after.DataOffset != before.DataOffset ||
                after.DataSize != before.DataSize || after.DataType != before.DataType)
                throw new InvalidDataException("rebuilt target identity mismatch: " + c.ExpectedPath);
            int slash = c.NormalizedPath.LastIndexOf('/');
            if (slash <= 0) throw new InvalidDataException("target must have a directory");
            uint folder = Find(c.NormalizedPath[..slash]), name = Find(c.NormalizedPath[(slash + 1)..]);
            if (folder != unchecked((uint)after.PathOffset) || name != unchecked((uint)after.NameOffset))
                throw new InvalidDataException("rebuilt target does not match client lookup winner: " + c.NormalizedPath);
            ulong key = ((ulong)folder << 32) | name;
            if (!wantedPairs.TryAdd(key, 0)) throw new InvalidDataException("duplicate rebuilt target identity");
        }
        foreach ((uint name, uint folder) in Pvf110HashTable.ReadPairs(hash))
        {
            ulong key = ((ulong)folder << 32) | name;
            if (wantedPairs.TryGetValue(key, out int n)) wantedPairs[key] = n + 1;
        }
        if (wantedPairs.Values.Any(n => n != 1)) throw new InvalidDataException("rebuilt target HASH pair absent or duplicated");
    }

    private static void AppendPathRepairReport(string path, object row)
    {
        using var stream = new FileStream(path, FileMode.Append, FileAccess.Write, FileShare.Read);
        using var writer = new StreamWriter(stream, new UTF8Encoding(false), leaveOpen: true);
        writer.WriteLine(JsonSerializer.Serialize(row)); writer.Flush(); stream.Flush(true);
    }

    private static int ResumePathRepairManifest(string reportPath)
    {
        string path = Path.GetFullPath(reportPath);
        PathRepairReady? ready = null;
        bool complete = false;
        foreach (string line in File.ReadLines(path, Encoding.UTF8))
        {
            using JsonDocument doc = JsonDocument.Parse(line);
            if (!doc.RootElement.TryGetProperty("stage", out JsonElement stage) && !doc.RootElement.TryGetProperty("Stage", out stage)) continue;
            if (stage.GetString() == "ready") ready = JsonSerializer.Deserialize<PathRepairReady>(line);
            if (stage.GetString() == "complete") complete = true;
        }
        if (complete) throw new InvalidOperationException("report is already complete");
        if (ready == null) throw new InvalidDataException("report has no ready identity record");
        UpdatePathRepairManifest(ready);
        AppendPathRepairReport(path, new { stage = "complete", resumed = true });
        Console.WriteLine("repair-client-paths manifest recovery complete");
        return 0;
    }

    private static void CheckPathRepairManifestHeader(string manifestPath, string pvfPath, string expectedPvfSha)
    {
        var values = new Dictionary<string, string>(StringComparer.Ordinal);
        using var reader = new StreamReader(manifestPath, Encoding.UTF8, true);
        while (reader.ReadLine() is string line && line.StartsWith('#'))
        {
            foreach (string key in new[] { "pvf-path", "pvf-sha256", "pvf-size", "pvf-mtime" })
                if (line.StartsWith("# " + key + "=", StringComparison.Ordinal) && !values.TryAdd(key, line[(key.Length + 3)..]))
                    throw new InvalidDataException("duplicate manifest header: " + key);
        }
        if (values.Count != 4 || !Path.GetFullPath(values["pvf-path"]).Equals(pvfPath, StringComparison.OrdinalIgnoreCase) ||
            !values["pvf-sha256"].Equals(expectedPvfSha, StringComparison.OrdinalIgnoreCase) ||
            !long.TryParse(values["pvf-size"], out long length) || length != new FileInfo(pvfPath).Length ||
            !long.TryParse(values["pvf-mtime"], out long mtime) || mtime != File.GetLastWriteTimeUtc(pvfPath).Ticks)
            throw new InvalidDataException("manifest PVF identity is stale or ambiguous; no source baseline was changed");
    }

    private static void UpdatePathRepairManifest(PathRepairReady ready)
    {
        if (new FileInfo(ready.PvfPath).Length != ready.ReplacementPvfSize ||
            !Sha256File(ready.PvfPath).Equals(ready.ReplacementPvfSha256, StringComparison.OrdinalIgnoreCase))
            throw new IOException("live PVF does not match the staged replacement; refusing manifest update");
        if (!Sha256File(ready.ManifestPath).Equals(ready.OriginalManifestSha256, StringComparison.OrdinalIgnoreCase))
            throw new IOException("manifest changed after preflight; refusing to overwrite it");
        long oldManifestMtime = File.GetLastWriteTimeUtc(ready.ManifestPath).Ticks;
        string temp = Path.Combine(Path.GetDirectoryName(ready.ManifestPath)!, ".client-path-manifest-" + Guid.NewGuid().ToString("N") + ".tmp");
        bool created = false;
        try
        {
            using (var input = new FileStream(ready.ManifestPath, FileMode.Open, FileAccess.Read, FileShare.Read, 1 << 20))
            using (var output = new FileStream(temp, FileMode.CreateNew, FileAccess.Write, FileShare.None, 1 << 20))
            {
                created = true;
                var keys = new Dictionary<string, string>(StringComparer.Ordinal)
                {
                    ["# pvf-sha256="] = ready.ReplacementPvfSha256,
                    ["# pvf-size="] = ready.ReplacementPvfSize.ToString(System.Globalization.CultureInfo.InvariantCulture),
                    ["# pvf-mtime="] = File.GetLastWriteTimeUtc(ready.PvfPath).Ticks.ToString(System.Globalization.CultureInfo.InvariantCulture),
                };
                var changed = new HashSet<string>(StringComparer.Ordinal);
                while (true)
                {
                    using var line = new MemoryStream();
                    int b;
                    while ((b = input.ReadByte()) != -1) { line.WriteByte((byte)b); if (b == '\n') break; }
                    if (line.Length == 0) break;
                    byte[] bytes = line.ToArray();
                    if (bytes[0] != (byte)'#') { output.Write(bytes); input.CopyTo(output); break; }
                    string text = Encoding.UTF8.GetString(bytes);
                    string? key = keys.Keys.FirstOrDefault(k => text.StartsWith(k, StringComparison.Ordinal));
                    if (key == null) output.Write(bytes);
                    else
                    {
                        if (!changed.Add(key)) throw new InvalidDataException("duplicate manifest identity header");
                        string ending = text.EndsWith("\r\n", StringComparison.Ordinal) ? "\r\n" : text.EndsWith('\n') ? "\n" : "";
                        byte[] replacement = Encoding.UTF8.GetBytes(key + keys[key] + ending);
                        output.Write(replacement);
                    }
                }
                if (changed.Count != keys.Count) throw new InvalidDataException("manifest missing identity headers");
                output.Flush(true);
            }
            if (!Sha256File(ready.ManifestPath).Equals(ready.OriginalManifestSha256, StringComparison.OrdinalIgnoreCase))
                throw new IOException("manifest changed during update; refusing replacement");
            File.Replace(temp, ready.ManifestPath, null, ignoreMetadataErrors: true);
            created = false;
            // The existing sync index validates manifest size and mtime. Even if
            // all replacement headers have the same byte length, make its old
            // fingerprint invalid without touching the index or source rows.
            if (File.GetLastWriteTimeUtc(ready.ManifestPath).Ticks == oldManifestMtime)
                File.SetLastWriteTimeUtc(ready.ManifestPath, new DateTime(oldManifestMtime, DateTimeKind.Utc).AddSeconds(2));
            if (File.GetLastWriteTimeUtc(ready.ManifestPath).Ticks == oldManifestMtime)
                throw new IOException("manifest was replaced but its previous index fingerprint remains valid");
        }
        finally
        {
            if (created)
                try { File.Delete(temp); }
                catch (Exception ex) when (ex is IOException or UnauthorizedAccessException)
                { Console.Error.WriteLine($"failed to remove this invocation's temporary manifest {temp}: {ex.Message}"); }
        }
    }
}
