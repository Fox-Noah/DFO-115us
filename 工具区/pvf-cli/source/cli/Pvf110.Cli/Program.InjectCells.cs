using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private static int InjectCells(string[] args, bool allowNativeFloat = false)
    {
        if (args.Length < 2)
            throw new ArgumentException("inject-cells <manifest.json> [outdir] [--check]");
        bool check = false, allowTypeConversion = false;
        string? directory = null;
        foreach (string argument in args.Skip(2))
        {
            if (argument == "--check" && !check) check = true;
            else if (argument == "--allow-type-conversion" && allowNativeFloat && !allowTypeConversion) allowTypeConversion = true;
            else if (!argument.StartsWith("--", StringComparison.Ordinal) && directory is null) directory = argument;
            else throw new ArgumentException("Unexpected inject-cells argument: " + argument);
        }
        var options = new JsonSerializerOptions { UnmappedMemberHandling = JsonUnmappedMemberHandling.Disallow };
        CellPatchManifest plan = JsonSerializer.Deserialize<CellPatchManifest>(File.ReadAllText(args[1], Encoding.UTF8), options)
            ?? throw new InvalidDataException("Missing inject-cells manifest");
        if (plan.Schema != "pvf110-cell-patch-v1" || plan.Entries is null || plan.Entries.Count == 0)
            throw new InvalidDataException("Manifest requires schema=pvf110-cell-patch-v1 and nonempty entries");
        Archive archive = RequirePvf110(Open());
        var lookup = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < archive.Count; i++) lookup.TryAdd(NormalizeArchivePath(archive.FilePath(i)), i);
        var selected = new HashSet<int>();
        var edits = new Dictionary<int, byte[]>();
        var report = new List<string> { "path\tcell_index\texpected_hex\treplacement_hex\tbefore_sha256\tafter_sha256" };
        int cells = 0;
        foreach (CellPatchEntry entry in plan.Entries)
        {
            if (entry is null || string.IsNullOrWhiteSpace(entry.Path))
                throw new InvalidDataException("Manifest contains an empty entry path");
            string path = NormalizeArchivePath(entry.Path);
            if (!lookup.TryGetValue(path, out int index) || archive.DataType(index) != 1)
                throw new InvalidDataException("Missing or non-type-1 target: " + path);
            if (!selected.Add(index)) throw new InvalidDataException("Duplicate target path: " + path);
            byte[] before = archive.ReadEntry(index);
            byte[] after = GuardedCellPatch.Apply(before, entry, allowNativeFloat, allowTypeConversion);
            string afterSha = Convert.ToHexString(SHA256.HashData(after)).ToLowerInvariant();
            foreach (CellPatchChange change in entry.Changes)
                report.Add($"{path}\t{change.CellIndex}\t{change.ExpectedHex}\t{change.ReplacementHex}\t{entry.ExpectedSha256}\t{afterSha}");
            cells += entry.Changes.Count;
            if (!before.AsSpan().SequenceEqual(after)) edits.Add(index, after);
        }
        Console.WriteLine($"inject-cells preflight: entries={selected.Count} cells={cells} changed_entries={edits.Count} mode={(check ? "check" : "write")}");
        if (check || edits.Count == 0) return 0; // No output files in preflight/no-op mode.

        string outDir = Path.GetFullPath(directory ?? Path.Combine(OutputRoot, "inject-cells"));
        string outPath = Path.Combine(outDir, "Script.pvf");
        string skPath = Path.Combine(outDir, "sk.dat");
        string reportPath = Path.Combine(outDir, "inject-cells-report.tsv");
        if (outPath.Equals(Path.GetFullPath(PvfPath), StringComparison.OrdinalIgnoreCase) ||
            (ResolveSkDatPath(PvfPath) is string inputSk && skPath.Equals(Path.GetFullPath(inputSk), StringComparison.OrdinalIgnoreCase)))
            throw new InvalidDataException("Output must be a temporary CLI directory, not the live archive directory");
        foreach (string path in new[] { outPath, skPath, reportPath })
            if (File.Exists(path)) throw new IOException("Output already exists; inspect the previous outcome first: " + path);
        Directory.CreateDirectory(outDir);
        bool madePvf = false, madeSk = false, madeReport = false;
        try
        {
            var original = archive.Pvf110!;
            byte[] sk;
            using (var stream = new FileStream(outPath, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, 1 << 20))
            {
                madePvf = true;
                (_, sk) = Pvf110Rebuilder.RebuildToStream(original, stream,
                    e => edits.TryGetValue(e.Index, out byte[]? content) ? content : original.ReadEntry(e),
                    new BatchProgressReporter(), e => edits.ContainsKey(e.Index));
            }
            using (var stream = new FileStream(skPath, FileMode.CreateNew, FileAccess.Write, FileShare.None))
            {
                madeSk = true;
                stream.Write(sk);
            }
            var rebuilt = Pvf110Reader.OpenPvf(outPath, skPath, ClientExePath);
            VerifyCellPatchArchive(original, rebuilt, edits);
            using (var stream = new FileStream(reportPath, FileMode.CreateNew, FileAccess.Write, FileShare.None))
            {
                madeReport = true;
                using var writer = new StreamWriter(stream, new UTF8Encoding(false));
                foreach (string line in report) writer.WriteLine(line);
            }
            Console.WriteLine($"inject-cells done: {outPath} entries={edits.Count} sk_unchanged={sk.AsSpan().SequenceEqual(original.SkDatBytes)}; temporary output requires immediate deployment and removal");
            return 0;
        }
        catch
        {
            // Only this invocation's created files are eligible for cleanup.
            foreach ((string path, bool made) in new[] { (reportPath, madeReport), (skPath, madeSk), (outPath, madePvf) })
                if (made)
                    try { File.Delete(path); }
                    catch (IOException error) { Console.Error.WriteLine($"Failed temporary output cleanup: {path}: {error.Message}"); }
                    catch (UnauthorizedAccessException error) { Console.Error.WriteLine($"Failed temporary output cleanup: {path}: {error.Message}"); }
            throw;
        }
    }

    private static void VerifyCellPatchArchive(Pvf110Reader original, Pvf110Reader rebuilt, Dictionary<int, byte[]> edits,
        bool allowNameTableChange = false)
    {
        // allowNameTableChange：当本次写回引入了名称池外的新字符串（namePool.GetOrAdd 追加到 utf16 池尾）时，
        // name 表段会按设计增长；此时只豁免该段的逐字节相等，条目数/组数/哈希表仍必须完全不变。
        if (original.Entries.Count != rebuilt.Entries.Count || original.Groups.Count != rebuilt.Groups.Count ||
            !original.HashEncrypted.AsSpan().SequenceEqual(rebuilt.HashEncrypted) ||
            (!allowNameTableChange && !original.NameTableBytes.AsSpan().SequenceEqual(rebuilt.NameTableBytes)))
            throw new InvalidDataException("inject-cells changed entry count, group count, hash or name table");
        var touchedGroups = edits.Keys.Select(i => original.Entries[i].ChunkIndex).ToHashSet();
        int checkedEntries = 0, copiedGroups = 0;
        for (int i = 0; i < original.Entries.Count; i++)
        {
            Pvf110Entry old = original.Entries[i], current = rebuilt.Entries[i];
            int expectedLength = edits.TryGetValue(i, out byte[]? declared) ? declared.Length : old.DataSize;
            if (old.Index != current.Index || old.NameOffset != current.NameOffset || old.PathOffset != current.PathOffset ||
                old.ChunkIndex != current.ChunkIndex || expectedLength != current.DataSize || old.DataType != current.DataType ||
                (!touchedGroups.Contains(old.ChunkIndex) && old.DataOffset != current.DataOffset))
                throw new InvalidDataException($"inject-cells changed entry metadata #{i}");
            if (!touchedGroups.Contains(old.ChunkIndex)) continue;
            byte[] expected = edits.TryGetValue(i, out byte[]? edited) ? edited : original.ReadEntry(old);
            if (!expected.AsSpan().SequenceEqual(rebuilt.ReadEntry(current)))
                throw new InvalidDataException($"inject-cells changed an undeclared byte in entry #{i}");
            checkedEntries++;
        }
        for (int group = 0; group < original.Groups.Count; group++)
        {
            if (touchedGroups.Contains(group)) continue;
            if (original.Groups[group].original != rebuilt.Groups[group].original)
                throw new InvalidDataException($"inject-cells changed untouched group size #{group}");
            int oldStart = group == 0 ? 0 : original.Groups[group - 1].cumulative;
            int newStart = group == 0 ? 0 : rebuilt.Groups[group - 1].cumulative;
            int oldSize = original.Groups[group].cumulative - oldStart;
            int newSize = rebuilt.Groups[group].cumulative - newStart;
            if (oldSize != newSize || !original.Stream.AsSpan(original.Layout.BodyOffset + oldStart, oldSize)
                .SequenceEqual(rebuilt.Stream.AsSpan(rebuilt.Layout.BodyOffset + newStart, newSize)))
                throw new InvalidDataException($"inject-cells changed untouched group #{group}");
            copiedGroups++;
        }
        Console.WriteLine($"verify ok: all {checkedEntries} entries in edited groups; all {copiedGroups} untouched encrypted groups byte-identical; entry identity/type and name/hash unchanged; only declared edited lengths may differ");
    }

    private static int InjectCellsTest()
    {
        byte[] Cell(byte type, byte[] value) => new[] { type }.Concat(value).ToArray();
        byte[] integer = Cell(Pvf110Compiled.TagI32, BitConverter.GetBytes(29));
        byte[] floating = Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(1.5f));
        byte[] tag = Cell(Pvf110Compiled.TagS03, BitConverter.GetBytes(123));
        byte[] source = tag.Concat(integer).Concat(floating).Concat(tag).ToArray();
        CellPatchEntry Plan(params CellPatchChange[] changes) => new()
        { Path = "synthetic.mob", ExpectedSha256 = Convert.ToHexString(SHA256.HashData(source)), Changes = changes.ToList() };
        CellPatchChange Change(int index, byte[] before, byte[] after) => new()
        { CellIndex = index, ExpectedHex = Convert.ToHexString(before), ReplacementHex = Convert.ToHexString(after) };
        int assertions = 0;
        void Assert(bool value) { if (!value) throw new Exception("inject-cells test assertion failed"); assertions++; }
        void Reject(CellPatchEntry plan, byte[]? bytes = null, bool allowNativeFloat = false, bool allowTypeConversion = false)
        {
            try { GuardedCellPatch.Apply(bytes ?? source, plan, allowNativeFloat, allowTypeConversion); }
            catch (InvalidDataException) { assertions++; return; }
            throw new Exception("inject-cells accepted an invalid plan");
        }
        var ci = Change(1, integer, Cell(Pvf110Compiled.TagI32, BitConverter.GetBytes(100)));
        var cf = Change(2, floating, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(0.75f)));
        byte[] result = GuardedCellPatch.Apply(source, Plan(ci));
        Assert(result.AsSpan(0, 5).SequenceEqual(tag) && result.AsSpan(15, 5).SequenceEqual(tag));
        Assert(BitConverter.ToInt32(result, 6) == 100 && result.AsSpan(10, 5).SequenceEqual(floating));
        Assert(BitConverter.ToInt32(source, 6) == 29 && BitConverter.ToSingle(source, 11) == 1.5f);
        Assert(GuardedCellPatch.Apply(source, Plan(Change(1, integer, integer))).AsSpan().SequenceEqual(source));
        Reject(Plan(ci, ci));
        Reject(Plan(Change(-1, integer, integer)));
        Reject(Plan(Change(4, integer, integer)));
        Reject(Plan(Change(0, tag, tag)));
        Reject(Plan(Change(1, integer, floating)));
        Reject(Plan(cf)); // Existing floats remain untouched, even for finite replacements.
        Reject(Plan(Change(2, floating, floating)));
        Reject(Plan(Change(1, Cell(Pvf110Compiled.TagI32, BitConverter.GetBytes(30)), integer)));
        Reject(Plan(Change(2, floating, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(float.NaN)))));
        Reject(Plan(Change(2, floating, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(float.PositiveInfinity)))));
        Reject(Plan());
        var stale = Plan(ci); stale.ExpectedSha256 = new string('0', 64); Reject(stale);
        var shortHex = Plan(new CellPatchChange { CellIndex = 1, ExpectedHex = "00", ReplacementHex = "00" }); Reject(shortHex);
        var badHex = Plan(new CellPatchChange { CellIndex = 1, ExpectedHex = "ZZZZZZZZZZ", ReplacementHex = Convert.ToHexString(integer) }); Reject(badHex);
        Reject(Plan(ci), source.Concat(new byte[] { 0 }).ToArray());
        var lateFailure = Plan(ci, Change(2, floating, integer)); Reject(lateFailure);
        Assert(BitConverter.ToInt32(source, 6) == 29); // A failed later guard cannot partially mutate the input.
        byte[] native = GuardedCellPatch.Apply(source, Plan(ci, cf), true);
        Assert(BitConverter.ToInt32(native, 6) == 100 && BitConverter.ToSingle(native, 11) == 0.75f);
        Assert(native.AsSpan(0, 5).SequenceEqual(tag) && native.AsSpan(15, 5).SequenceEqual(tag));
        Reject(Plan(Change(0, tag, tag)), allowNativeFloat: true);
        Reject(Plan(Change(1, integer, floating)), allowNativeFloat: true);
        Reject(Plan(Change(2, floating, integer)), allowNativeFloat: true);
        Reject(Plan(Change(2, floating, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(float.NaN)))), allowNativeFloat: true);
        Reject(Plan(Change(2, floating, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(float.PositiveInfinity)))), allowNativeFloat: true);
        Assert(BitConverter.ToInt32(source, 6) == 29 && BitConverter.ToSingle(source, 11) == 1.5f);
        byte[] fractional = Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(1.3f));
        byte[] converted = GuardedCellPatch.Apply(source, Plan(Change(1, integer, fractional)), true, true);
        Assert(converted.AsSpan(5, 5).SequenceEqual(fractional) && converted.AsSpan(10).SequenceEqual(source.AsSpan(10)));
        var restore = new CellPatchEntry
        {
            Path = "synthetic.mob", ExpectedSha256 = Convert.ToHexString(SHA256.HashData(converted)),
            Changes = new() { Change(1, fractional, integer) }
        };
        Assert(GuardedCellPatch.Apply(converted, restore, true, true).AsSpan().SequenceEqual(source));
        Reject(Plan(Change(1, integer, Cell(Pvf110Compiled.TagF32, BitConverter.GetBytes(float.NaN)))), allowNativeFloat: true, allowTypeConversion: true);
        Console.WriteLine($"inject-cells synthetic tests passed: assertions={assertions}; I32-only, original-type numeric, and explicit numeric conversion modes; no archive opened or generated");
        return 0;
    }
}
