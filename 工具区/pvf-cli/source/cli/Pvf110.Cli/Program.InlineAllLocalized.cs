using System.Diagnostics;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private sealed record InlineCell(int Offset, int OriginalMagic);
    private static readonly Regex InlineSourceAtoms = new(
        @"(?<quote>`(?:\\.|[^`\\])*`)|(?<comment>//[^\r\n]*)|(?<reference>(?:\{S08\})?<\d+::[^>\r\n]+>)",
        RegexOptions.Compiled | RegexOptions.CultureInvariant);
    private static string QuoteInlineValue(string s) => "`" + s.Replace("\\", "\\\\")
        .Replace("\r", "\\r").Replace("\n", "\\n").Replace("\t", "\\t").Replace("`", "\\`") + "`";
    private static readonly Regex LocalizedBreakEscape = new(@"\\+(r\\+n|n|r)", RegexOptions.Compiled);
    private static string LocalizedLineBreaks(string s) => LocalizedBreakEscape.Replace(s,
        m => m.Groups[1].Value == "r" ? "\r" : "\n");

    // Direct value cells only. Labels, numbers, offsets, entry identity, and
    // expressions which are not complete <table::key> references are retained.
    private static int InlineAllLocalized(string[] args)
    {
        if (args.Length < 3) throw new ArgumentException("inline-all-localized <script-dir> <report-dir> [--apply]");
        bool apply = args.Contains("--apply");
        bool normalizeInlined = args.Contains("--normalize-inlined");
        int pathsArgument = Array.IndexOf(args, "--paths");
        HashSet<string>? selectedPaths = pathsArgument >= 0
            ? File.ReadLines(args[pathsArgument + 1]).Where(s => s.Length != 0 && !s.StartsWith('#'))
                .Select(s => s.Replace('\\', '/')).ToHashSet(StringComparer.OrdinalIgnoreCase) : null;
        if (normalizeInlined && selectedPaths is null)
            throw new ArgumentException("--normalize-inlined requires --paths from the earlier inline report");
        string sourceDir = Path.GetFullPath(args[1]), reportDir = Path.GetFullPath(args[2]);
        Directory.CreateDirectory(reportDir);
        var timer = Stopwatch.StartNew();
        var archive = RequirePvf110(Open());
        var reader = archive.Pvf110!;
        int listIndex = FindEntryIndex(archive, "list/n_string.lst");
        if (listIndex < 0) throw new InvalidDataException("list/n_string.lst missing");
        var tables = new Dictionary<int, Dictionary<string, string>>();
        var tablePaths = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        int pending = -1;
        foreach (var (tag, value, _) in archive.Compiled.DecodeTokens(archive.ReadEntry(listIndex)))
        {
            if (tag == 0) pending = (int)value;
            else if (pending >= 0 && value is string path)
            { tablePaths.Add(path.Replace('\\', '/'), pending); pending = -1; }
        }
        var duplicateKeys = new List<string>();
        for (int i = 0; i < archive.Count; i++)
        {
            if (archive.DataType(i) == 1) continue;
            if (!tablePaths.TryGetValue(archive.FilePath(i), out int id)) continue;
            var map = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (string line in Encoding.Unicode.GetString(archive.ReadEntry(i)).TrimStart('\uFEFF').Split('\n'))
            {
                string row = line.TrimEnd('\r');
                if (row.TrimStart().StartsWith("//")) continue;
                int sep = row.IndexOf('>');
                if (sep < 1) continue;
                string key = row[..sep].Trim(), text = row[(sep + 1)..];
                if (!map.TryAdd(key, text) && map[key] != text) duplicateKeys.Add($"{id}::{key}");
            }
            tables.Add(id, map);
        }
        var unresolved = new Dictionary<string, long>(StringComparer.Ordinal);
        string? ResolveReference(string reference, bool countMissing = true)
        {
            if (!TryInlineReference(reference, out int id, out string key)) return null;
            var chain = new HashSet<string>(StringComparer.Ordinal);
            string current = reference;
            while (chain.Add(current))
            {
                if (!tables.TryGetValue(id, out var map) || !map.TryGetValue(key, out string? text)) break;
                if (!TryInlineReference(text, out id, out key)) return LocalizedLineBreaks(text);
                current = text;
            }
            if (countMissing) { unresolved.TryGetValue(current, out long n); unresolved[current] = n + 1; }
            return null;
        }
        // Restrict repair of already-direct cells to actual localized values
        // and the explicit paths changed by the earlier inline operation.
        var directValues = tables.Values.SelectMany(t => t.Values).Distinct(StringComparer.Ordinal)
            .Where(s => normalizeInlined && LocalizedLineBreaks(s) != s)
            .ToDictionary(s => s, LocalizedLineBreaks, StringComparer.Ordinal);
        var quotedDirectValues = directValues.ToDictionary(kv => QuoteInlineValue(kv.Key),
            kv => QuoteInlineValue(kv.Value), StringComparer.Ordinal);
        // Index reference magics once; never resolve every non-reference cell.
        var references = new Dictionary<int, string>();
        var resolved = new Dictionary<int, string>();
        foreach (bool wide in new[] { false, true })
        {
            byte[] bytes = wide ? reader.Utf16Pool : reader.Utf8Pool;
            for (int start = 0, end; start < bytes.Length; start = end + (wide ? 2 : 1))
            {
                end = start;
                while (end < bytes.Length && (bytes[end] != 0 || wide && end + 1 < bytes.Length && bytes[end + 1] != 0)) end += wide ? 2 : 1;
                if (!normalizeInlined && bytes[start] != (byte)'<') continue;
                int magic = wide ? start | 1 : checked(start * 2);
                string text = archive.Compiled.Resolve(magic);
                if (TryInlineReference(text, out _, out _)) references[magic] = text;
                else if (directValues.TryGetValue(text, out string? normalized)) resolved[magic] = normalized;
            }
        }
        var edits = new Dictionary<int, List<InlineCell>>();
        long tokens = 0, typedReferences = 0, literalReferences = 0;
        var roots = new Dictionary<string, int>();
        var order = Enumerable.Range(0, archive.Count).Where(i => archive.DataType(i) == 1)
            .Where(i => selectedPaths is null || selectedPaths.Contains(archive.FilePath(i)))
            .OrderBy(i => reader.Entries[i].ChunkIndex).ToArray();
        for (int scanned = 0; scanned < order.Length; scanned++)
        {
            int index = order[scanned]; byte[] data = archive.ReadEntry(index);
            if (data.Length % 5 != 0) throw new InvalidDataException("Invalid compiled width: " + archive.FilePath(index));
            List<InlineCell>? cells = null;
            for (int pos = 0; pos < data.Length; pos += 5)
            {
                if (data[pos] is not (6 or 8)) continue;
                int magic = BitConverter.ToInt32(data, pos + 1);
                if (!resolved.TryGetValue(magic, out string? value))
                {
                    if (!references.TryGetValue(magic, out string? reference)) continue;
                    value = ResolveReference(reference); if (value is null) continue; resolved[magic] = value;
                }
                (cells ??= new()).Add(new(pos, magic));
                if (data[pos] == 8) typedReferences++; else literalReferences++;
                tokens++;
            }
            if (cells is not null)
            {
                edits.Add(index, cells); string root = archive.FilePath(index).Split('/')[0];
                roots.TryGetValue(root, out int n); roots[root] = n + 1;
            }
            if (scanned % 250000 == 0) Console.WriteLine($"inline scan {scanned}/{order.Length} files; changed={edits.Count} refs={tokens}; {timer.Elapsed.TotalSeconds:F1}s");
        }
        var paths = edits.Keys.Select(archive.FilePath).Order(StringComparer.Ordinal).ToArray();
        File.WriteAllLines(Path.Combine(reportDir, "paths.txt"), paths, new UTF8Encoding(false));
        File.WriteAllLines(Path.Combine(reportDir, "unresolved.tsv"), unresolved.OrderByDescending(kv => kv.Value).Select(kv => $"{kv.Value}\t{kv.Key}"), new UTF8Encoding(false));
        File.WriteAllLines(Path.Combine(reportDir, "duplicate-keys.txt"), duplicateKeys, new UTF8Encoding(false));
        void Report(string state, object? verification = null) => File.WriteAllText(Path.Combine(reportDir, "result.json"),
            System.Text.Json.JsonSerializer.Serialize(new { state, apply, scanned = order.Length, modified = edits.Count,
                added = 0, touched = 0, missing = 0, references = tokens, typedReferences, literalReferences,
                tables = tables.Count, roots, unresolvedKeys = unresolved.Count, conflictingTableKeys = duplicateKeys.Count,
                elapsedSeconds = timer.Elapsed.TotalSeconds, verification }, new System.Text.Json.JsonSerializerOptions { WriteIndented = true }), new UTF8Encoding(false));
        Report("planned");
        Console.WriteLine($"inline plan: files={edits.Count} refs={tokens} unresolved={unresolved.Count} tables={tables.Count} elapsed={timer.Elapsed.TotalSeconds:F1}s apply={apply}");
        if (!apply || edits.Count == 0) return 0;
        if (duplicateKeys.Count != 0) throw new InvalidDataException("Conflicting localization keys require explicit resolution; see duplicate-keys.txt");

        var pool = Pvf110NamePool.FromReader(reader);
        var replacements = resolved.ToDictionary(kv => kv.Key, kv => pool.GetOrAdd(kv.Value));
        byte[] Patched(int index)
        {
            byte[] content = archive.ReadEntry(index);
            if (edits.TryGetValue(index, out var cells)) foreach (var cell in cells)
            { content[cell.Offset] = 6; BitConverter.GetBytes(replacements[cell.OriginalMagic]).CopyTo(content, cell.Offset + 1); }
            return content;
        }
        string temporary = Path.Combine(reportDir, "inline.pending.pvf");
        byte[] rebuiltSk;
        using (var output = new FileStream(temporary, FileMode.Create, FileAccess.ReadWrite, FileShare.None, 1 << 20))
        {
            (_, rebuiltSk) = Pvf110Rebuilder.RebuildToStream(reader, output, e => Patched(e.Index),
                new BatchProgressReporter(), e => edits.ContainsKey(e.Index), namePool: pool);
        }
        var rebuilt = Pvf110Reader.Open(rebuiltSk, File.ReadAllBytes(temporary));
        bool skDatChanged = !rebuiltSk.AsSpan().SequenceEqual(reader.SkDatBytes);
        if (skDatChanged && !reader.ChunkKeys.Select((key, i) => key.AsSpan().SequenceEqual(rebuilt.ChunkKeys[i])).All(same => same))
            throw new InvalidDataException("Existing archive keys changed; live archive retained");
        var groups = edits.Keys.Select(i => reader.Entries[i].ChunkIndex).ToHashSet();
        if (reader.Entries.Count != rebuilt.Entries.Count || reader.Groups.Count != rebuilt.Groups.Count ||
            !reader.HashEncrypted.AsSpan().SequenceEqual(rebuilt.HashEncrypted)) throw new InvalidDataException("Archive identity changed");
        int verified = 0, unchangedGroups = 0;
        foreach (int index in Enumerable.Range(0, archive.Count).OrderBy(i => reader.Entries[i].ChunkIndex))
        {
            var before = reader.Entries[index]; var after = rebuilt.Entries[index];
            if (before.Index != after.Index || before.NameOffset != after.NameOffset || before.PathOffset != after.PathOffset ||
                before.ChunkIndex != after.ChunkIndex || before.DataType != after.DataType || before.DataSize != after.DataSize)
                throw new InvalidDataException("Changed entry metadata: " + archive.FilePath(index));
            if (!groups.Contains(before.ChunkIndex)) continue;
            if (!Patched(index).AsSpan().SequenceEqual(rebuilt.ReadEntry(after))) throw new InvalidDataException("Changed undeclared cell: " + archive.FilePath(index));
            verified++;
        }
        for (int group = 0; group < reader.Groups.Count; group++)
        {
            if (groups.Contains(group)) continue;
            int a = group == 0 ? 0 : reader.Groups[group - 1].cumulative;
            int b = group == 0 ? 0 : rebuilt.Groups[group - 1].cumulative;
            int count = reader.Groups[group].cumulative - a;
            if (count != rebuilt.Groups[group].cumulative - b || !reader.Stream.AsSpan(reader.Layout.BodyOffset + a, count)
                .SequenceEqual(rebuilt.Stream.AsSpan(rebuilt.Layout.BodyOffset + b, count))) throw new InvalidDataException("Untouched group changed: " + group);
            unchangedGroups++;
        }
        var compiled = new Pvf110Compiled(rebuilt);
        foreach (var (magic, newMagic) in replacements)
            if (compiled.Resolve(newMagic) != resolved[magic]) throw new InvalidDataException("Inline value mismatch");
        Report("archive-verified-source-pending", new { verified, unchangedGroups, appendedStrings = pool.AppendedCount, skDatChanged });

        // Existing plaintext files only: update value atoms, never export a new
        // script tree and never make thousands of loose backup files.
        var sourceUpdates = new Dictionary<string, ScriptEntry>(StringComparer.OrdinalIgnoreCase);
        int sourceChanged = 0, sourceMissing = 0, sourceProcessed = 0;
        Parallel.ForEach(paths, new ParallelOptions { MaxDegreeOfParallelism = 4 }, relative =>
        {
            string path = Path.Combine(sourceDir, relative.Replace('/', Path.DirectorySeparatorChar));
            if (!File.Exists(path)) { Interlocked.Increment(ref sourceMissing); return; }
            byte[] original = File.ReadAllBytes(path);
            bool bom = original.AsSpan().StartsWith(new byte[] { 0xEF, 0xBB, 0xBF });
            string text = new UTF8Encoding(false, true).GetString(original, bom ? 3 : 0, original.Length - (bom ? 3 : 0));
            string updated = InlineSourceAtoms.Replace(text, m =>
            {
                if (m.Groups["comment"].Success) return m.Value;
                if (quotedDirectValues.TryGetValue(m.Value, out string? normalized)) return normalized;
                string reference = m.Groups["quote"].Success ? m.Value[1..^1] : m.Value.StartsWith("{S08}") ? m.Value[5..] : m.Value;
                string? value = ResolveReference(reference, false);
                return value is null ? m.Value : QuoteInlineValue(value);
            });
            if (updated != text) { File.WriteAllText(path, updated, new UTF8Encoding(bom)); Interlocked.Increment(ref sourceChanged); }
            var info = new FileInfo(path);
            var sourceEntry = new ScriptEntry { DataType = 1, Size = info.Length, MtimeTicks = info.LastWriteTimeUtc.Ticks, Sha256 = Sha256File(path) };
            lock (sourceUpdates) sourceUpdates[relative] = sourceEntry;
            int processed = Interlocked.Increment(ref sourceProcessed);
            if (processed % 50000 == 0) Console.WriteLine($"inline source {processed}/{paths.Length}; changed={sourceChanged}; {timer.Elapsed.TotalSeconds:F1}s");
        });
        if (sourceMissing != 0) throw new InvalidDataException($"{sourceMissing} existing source files missing; live archive retained");
        // The extended key list retains the complete old prefix, so it also
        // opens the live/previous archive until the verified PVF is replaced.
        if (skDatChanged) File.WriteAllBytes(RequireSkDatPath(), rebuiltSk);
        File.Replace(temporary, PvfPath, null, ignoreMetadataErrors: true);
        string manifestPath = Path.Combine(sourceDir, ScriptMetaDirName, ScriptManifestFileName);
        if (File.Exists(manifestPath))
        {
            LookupManifestEntries(manifestPath, paths, out var header);
            RewriteManifestStreaming(manifestPath, PvfPath, Sha256File(PvfPath), new FileInfo(PvfPath).Length,
                Convert.ToHexString(SHA256.HashData(rebuiltSk)).ToLowerInvariant(), header!, sourceUpdates, new HashSet<string>(StringComparer.OrdinalIgnoreCase));
        }
        Report("deployed", new { verified, unchangedGroups, appendedStrings = pool.AppendedCount,
            skDatChanged, oldKeySlots = reader.ChunkKeys.Length, newKeySlots = rebuilt.ChunkKeys.Length,
            sourceChanged, sourceMissing, sourceManifestRefreshed = File.Exists(manifestPath) });
        Console.WriteLine($"inline done: modified={edits.Count} added=0 touched=0 missing=0 refs={tokens} sourceChanged={sourceChanged} verified={verified} unchangedGroups={unchangedGroups} elapsed={timer.Elapsed.TotalSeconds:F1}s");
        return 0;
    }

    private static int InlineAllLocalizedTest()
    {
        var values = new Dictionary<string, string> { ["<22::postfix_070_2>"] = "[武力 : B]", ["<3::name>"] = "名字\\n数值%d%%\\路径`", ["<3::empty>"] = "" };
        string Transform(string input) => InlineSourceAtoms.Replace(input, m =>
        {
            if (m.Groups["comment"].Success) return m.Value;
            string reference = m.Groups["quote"].Success ? m.Value[1..^1] : m.Value.StartsWith("{S08}") ? m.Value[5..] : m.Value;
            return values.TryGetValue(reference, out string? value) ? QuoteInlineValue(LocalizedLineBreaks(value)) : m.Value;
        });
        void Check(bool ok) { if (!ok) throw new InvalidDataException("inline localization fixture failed"); }
        Check(Transform("[name]\r\n\t{S08}<22::postfix_070_2>\r\n\t42\n") == "[name]\r\n\t`[武力 : B]`\r\n\t42\n");
        Check(Transform("\t<22::postfix_070_2>") == "\t`[武力 : B]`");
        Check(Transform("\t`<22::postfix_070_2>`") == "\t`[武力 : B]`");
        Check(Transform("// <22::postfix_070_2>\n\t1.0") == "// <22::postfix_070_2>\n\t1.0");
        Check(Transform("\t{S08}<999::unknown>") == "\t{S08}<999::unknown>");
        Check(Transform("\t{S08}<3::name>") == "\t`名字\\n数值%d%%\\\\路径\\``");
        Check(LocalizedLineBreaks("标题\\n效果\\r\\n下一行") == "标题\n效果\n下一行");
        Check(LocalizedLineBreaks("标题\\\\n效果") == "标题\n效果");
        Check(LocalizedLineBreaks("图\\目录\\t%d%%") == "图\\目录\\t%d%%");
        Check(LocalizedLineBreaks(LocalizedLineBreaks("标题\\n效果")) == "标题\n效果");
        Check(Transform("\t{S08}<3::empty>") == "\t``");
        Check(Transform(Transform("\t{S08}<3::name>")) == Transform("\t{S08}<3::name>"));
        Console.WriteLine("inline localization fixtures: typed/literal/quoted reference, Chinese, escapes, format placeholders, empty strings, comments, unknown keys and idempotence passed");
        return 0;
    }
}
