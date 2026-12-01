using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private readonly record struct RawAdditionRow(string Path, string File, int DataType, string ExpectedSha256);
    private readonly record struct RawStringRef(int Cell, string ExpectedHex, string ExpectedLiteral, string Literal, int Type);

    private static string StrictRawLiteral(byte[] utf8, byte[] utf16, int magic)
    {
        uint index = unchecked((uint)magic);
        bool wide = (index & 1) != 0;
        uint offset = wide ? index & ~1u : index >> 1;
        byte[] bytes = wide ? utf16 : utf8;
        if (offset >= bytes.Length || (wide && offset + 1 >= bytes.Length))
            throw new InvalidDataException($"raw string reference outside original pool: {index:X8}");
        int start = checked((int)offset), end = start;
        if (wide)
        {
            while (end + 1 < bytes.Length && (bytes[end] != 0 || bytes[end + 1] != 0)) end += 2;
            if (end + 1 >= bytes.Length) throw new InvalidDataException("unterminated raw UTF16 reference");
        }
        else
        {
            end = Array.IndexOf(bytes, (byte)0, start);
            if (end < 0) throw new InvalidDataException("unterminated raw UTF8 reference");
        }
        try { return (wide ? (Encoding)new UnicodeEncoding(false, false, true) : new UTF8Encoding(false, true)).GetString(bytes, start, end - start); }
        catch (DecoderFallbackException error) { throw new InvalidDataException("invalid raw string encoding", error); }
    }

    private static void ValidateRawReferences(byte[] raw, byte[] utf8, byte[] utf16, IReadOnlyDictionary<int, string> planned)
    {
        if (raw.Length == 0 || raw.Length % 5 != 0) throw new InvalidDataException("invalid raw type-1 cells");
        for (int offset = 0; offset < raw.Length; offset += 5)
        {
            if (raw[offset] is not (Pvf110Compiled.TagS03 or Pvf110Compiled.TagS06 or Pvf110Compiled.TagS08)) continue;
            int magic = BitConverter.ToInt32(raw, offset + 1);
            if (!planned.ContainsKey(magic)) _ = StrictRawLiteral(utf8, utf16, magic);
        }
    }

    private static RawStringRef[] ReadRawStringRefs(JsonElement row)
        => row.TryGetProperty("string_refs", out var refs) ? refs.EnumerateArray().Select(e => new RawStringRef(
            e.GetProperty("cell").GetInt32(), e.GetProperty("expected_hex").GetString()!,
            e.GetProperty("expected_literal").GetString()!, e.GetProperty("literal").GetString()!,
            e.GetProperty("type").GetInt32())).ToArray() : [];

    private static byte[] ApplyRawStringRefs(byte[] raw, RawStringRef[] refs, byte[] utf8, byte[] utf16,
        Pvf110NamePool pool, Dictionary<int, string> planned)
    {
        var selected = new HashSet<int>();
        // All guards are checked before allocating a literal or editing a cell.
        foreach (var change in refs)
        {
            if (!selected.Add(change.Cell) || change.Cell < 0 || change.Cell >= raw.Length / 5)
                throw new InvalidDataException("duplicate or out-of-range raw string cell");
            if (change.Type != Pvf110Compiled.TagS06 || raw[change.Cell * 5] != change.Type)
                throw new InvalidDataException("raw string fixups require original type=6 (S06)");
            if (change.ExpectedHex.Length != 10 || !Convert.ToHexString(raw.AsSpan(change.Cell * 5, 5)).Equals(change.ExpectedHex, StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("raw string cell before-byte guard mismatch");
            int oldMagic = BitConverter.ToInt32(raw, change.Cell * 5 + 1);
            if (StrictRawLiteral(utf8, utf16, oldMagic) != change.ExpectedLiteral)
                throw new InvalidDataException("raw string cell before-literal guard mismatch");
            if (string.IsNullOrEmpty(change.Literal) || change.Literal.Length > 32768 || change.Literal.Contains('\0'))
                throw new InvalidDataException("invalid new raw string literal");
            try { _ = new UnicodeEncoding(false, false, true).GetByteCount(change.Literal); }
            catch (EncoderFallbackException error) { throw new InvalidDataException("invalid new raw literal encoding", error); }
        }
        byte[] result = raw.ToArray();
        foreach (var change in refs)
        {
            int magic = pool.GetOrAdd(change.Literal);
            if (planned.TryGetValue(magic, out string? old) && old != change.Literal)
                throw new InvalidDataException("ambiguous planned raw literal index");
            planned[magic] = change.Literal;
            BitConverter.GetBytes(magic).CopyTo(result, change.Cell * 5 + 1);
        }
        ValidateRawReferences(result, utf8, utf16, planned);
        return result;
    }

    // Explicit type-1 raw additions keep extracted typed cells unchanged.
    // Legacy `add` infers type 2 for raw files; this command never guesses a type.
    private static List<Pvf110Addition> ValidateRawAdditionRows(
        IReadOnlyList<RawAdditionRow> rows, HashSet<string> existing)
    {
        if (rows.Count == 0) throw new InvalidDataException("raw additions manifest is empty");
        var selected = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        var additions = new List<Pvf110Addition>();
        foreach (var row in rows)
        {
            string path = row.Path.Replace('\\', '/');
            if (path.Length == 0 || path.StartsWith('/') || path.Contains(':') ||
                path.Split('/').Any(v => v.Length == 0 || v is "." or ".."))
                throw new InvalidDataException("invalid raw addition path: " + path);
            if (!selected.Add(path)) throw new InvalidDataException("duplicate raw addition path: " + path);
            if (existing.Contains(path)) throw new InvalidDataException("raw addition path already exists: " + path);
            if (row.DataType != 1) throw new InvalidDataException("raw additions require explicit data_type=1");
            string source = System.IO.Path.GetFullPath(row.File);
            if (System.IO.Path.GetExtension(source).Equals(".pvf", StringComparison.OrdinalIgnoreCase) ||
                System.IO.Path.GetFileName(source).Equals("sk.dat", StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("archive/key input cannot be a raw entry source");
            byte[] bytes = File.ReadAllBytes(source);
            string actual = Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();
            if (!actual.Equals(row.ExpectedSha256, StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("raw addition source SHA-256 mismatch: " + path);
            if (bytes.Length == 0 || bytes.Length % 5 != 0)
                throw new InvalidDataException("raw additions require nonempty 5-byte type-1 cells: " + path);
            additions.Add(new Pvf110Addition(path, bytes, row.DataType));
        }
        return additions;
    }

    // Entirely synthetic, in-memory producer using the official packer/reader.
    // No archive or key file is created, copied or retained by this test.
    private static void RawStringRebuildSyntheticTest()
    {
        byte[] Cell(byte type, int value) => new[] { type }.Concat(BitConverter.GetBytes(value)).ToArray();
        var names = new Pvf110NamePool(new byte[8], Encoding.UTF8.GetBytes("old8\0"), Encoding.Unicode.GetBytes("old16\0"));
        int folder = names.GetOrAdd("monster/test");
        int[] fileNames = Enumerable.Range(0, 4).Select(i => names.GetOrAdd($"{i}.mob")).ToArray();
        var (utf8, utf16) = names.Pools;
        byte[] nameTable = names.BuildNameTableBytes();
        byte[][] contents = [Cell(6, 1), Cell(8, 1).Concat(Cell(0xFE, int.MaxValue)).ToArray(), Cell(3, 1), Cell(0, 100)];
        byte[] CompressRaw(byte[] bytes)
        {
            using var output = new MemoryStream();
            using (var zlib = new System.IO.Compression.ZLibStream(output, System.IO.Compression.CompressionLevel.SmallestSize, true)) zlib.Write(bytes);
            return output.ToArray();
        }
        byte[][] groups = [CompressRaw(contents[0].Concat(contents[1]).ToArray()), CompressRaw(contents[2].Concat(contents[3]).ToArray())];
        var groupTable = new List<(int cumulative, int original)> { (groups[0].Length, contents[0].Length + contents[1].Length), (groups[0].Length + groups[1].Length, contents[2].Length + contents[3].Length) };
        byte[] hash = Pvf110HashTable.Encrypt(Pvf110HashTable.BuildPlainText(fileNames.Select(m => ((uint)m, (uint)folder)).ToList(), utf8, utf16));
        var header = new Pvf110Header { Magic = 0x69706B6E, Guid = new byte[20], EntryCount = 4, Padding = 0, BodySize = groupTable[^1].cumulative, GroupCount = 2, HashTableSize = hash.Length, NameTableSize = nameTable.Length };
        using var logical = new MemoryStream();
        byte[] headerBytes = new byte[Pvf110Crypto.HeaderSize];
        BitConverter.GetBytes(header.Magic).CopyTo(headerBytes, 0);
        BitConverter.GetBytes(header.EntryCount).CopyTo(headerBytes, 0x18);
        BitConverter.GetBytes(header.BodySize).CopyTo(headerBytes, 0x20);
        BitConverter.GetBytes(header.GroupCount).CopyTo(headerBytes, 0x24);
        BitConverter.GetBytes(header.HashTableSize).CopyTo(headerBytes, 0x28);
        BitConverter.GetBytes(header.NameTableSize).CopyTo(headerBytes, 0x2C);
        logical.Write(headerBytes);
        for (int i = 0; i < 4; i++)
        {
            foreach (int value in new[] { fileNames[i], folder, i / 2, i % 2 == 0 ? 0 : contents[i - 1].Length, contents[i].Length, 1 }) logical.Write(BitConverter.GetBytes(value));
        }
        logical.Write(hash); logical.Write(nameTable);
        foreach (var group in groupTable) { logical.Write(BitConverter.GetBytes(group.cumulative)); logical.Write(BitConverter.GetBytes(group.original)); }
        foreach (var body in groups) logical.Write(body);
        byte[][] keys = [RandomNumberGenerator.GetBytes(32)];
        var original = Pvf110Reader.Open(Pvf110Repack.BuildSkDat(keys), Pvf110Repack.PackPvf(logical.ToArray(), header, keys, groupTable, hashPreserved: true));
        var pool = Pvf110NamePool.FromReader(original);
        var planned = new Dictionary<int, string>();
        var fix = new RawStringRef(0, Convert.ToHexString(contents[0]), "old16", "Action/private.act", 6);
        byte[] replacement = ApplyRawStringRefs(contents[0], [fix], original.Utf8Pool, original.Utf16Pool, pool, planned);
        byte[] added = ApplyRawStringRefs(contents[0], [fix], original.Utf8Pool, original.Utf16Pool, pool, planned);
        if (pool.AppendedCount != 1) throw new Exception("same-session literal was not reused");
        var additions = new[] { new Pvf110Addition("monster/test/private.mob", added, 1) };
        pool.GetOrAdd(additions[0].Path);
        using var rebuiltBytes = new MemoryStream();
        (_, byte[] sk) = Pvf110Rebuilder.RebuildToStream(original, rebuiltBytes,
            e => e.Index == 0 ? replacement : throw new Exception("unmodified entry requested"), null, e => e.Index == 0, additions, Pvf110RebuildOptions.Default, pool);
        var rebuilt = Pvf110Reader.Open(sk, rebuiltBytes.ToArray());
        if (rebuilt.Entries.Count != 5 || rebuilt.Groups.Count != 3 || !sk.AsSpan().SequenceEqual(original.SkDatBytes) ||
            !rebuilt.Utf8Pool.AsSpan(0, original.Utf8Pool.Length).SequenceEqual(original.Utf8Pool) ||
            !rebuilt.Utf16Pool.AsSpan(0, original.Utf16Pool.Length).SequenceEqual(original.Utf16Pool))
            throw new Exception("same-session rebuild changed old pool prefix or counts/keys");
        for (int i = 0; i < 4; i++)
        {
            byte[] expected = i == 0 ? replacement : contents[i];
            if (!rebuilt.ReadEntry(rebuilt.Entries[i]).AsSpan().SequenceEqual(expected) || original.FilePath(original.Entries[i]) != rebuilt.FilePath(rebuilt.Entries[i]))
                throw new Exception("same-session rebuild changed an old identity/body");
        }
        int newMagic = BitConverter.ToInt32(replacement, 1);
        if (StrictRawLiteral(rebuilt.Utf8Pool, rebuilt.Utf16Pool, newMagic) != fix.Literal ||
            !rebuilt.ReadEntry(rebuilt.Entries[4]).AsSpan().SequenceEqual(added) ||
            !rebuilt.GroupData(1).AsSpan().SequenceEqual(original.GroupData(1)))
            throw new Exception("new raw/literal readback or untouched group mismatch");
        // S08 and unknown raw types are preserved without pretending to decode
        // unknown values as string offsets. S03 uses the official magic format.
        ValidateRawReferences(contents[1], original.Utf8Pool, original.Utf16Pool, planned);
        ValidateRawReferences(contents[2], original.Utf8Pool, original.Utf16Pool, planned);
        Console.WriteLine("same-session synthetic rebuild/readback ok: add+replacement, S03/S08/unknown preserved, old pools/bodies/group/key preserved; memory only");
    }

    private static int AddRawManifest(string manifestPath, string outDir, bool checkOnly)
    {
        using var doc = JsonDocument.Parse(File.ReadAllText(manifestPath));
        var root = doc.RootElement;
        if (root.GetProperty("schema").GetString() != "pvf110-raw-additions-v1")
            throw new InvalidDataException("unsupported raw additions manifest schema");
        bool guardedSource = root.TryGetProperty("source", out var source) && source.TryGetProperty("pvf_sha256", out _);
        if (guardedSource)
        {
            var pvfSha = source.GetProperty("pvf_sha256");
            using var stream = File.OpenRead(PvfPath);
            string actual = Convert.ToHexString(SHA256.HashData(stream)).ToLowerInvariant();
            if (!actual.Equals(pvfSha.GetString(), StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("raw additions input archive SHA-256 mismatch");
        }
        var rows = root.GetProperty("entries").EnumerateArray().Select(e => new RawAdditionRow(
            e.GetProperty("path").GetString()!, e.GetProperty("file").GetString()!,
            e.GetProperty("data_type").GetInt32(), e.GetProperty("expected_sha256").GetString()!)).ToList();
        var archive = Open();
        if (archive.Pvf110 == null) throw new InvalidOperationException("add-raw-manifest requires Pvf110");
        var r = archive.Pvf110;
        var existing = new HashSet<string>(Enumerable.Range(0, archive.Count).Select(i => archive.FilePath(i)), StringComparer.OrdinalIgnoreCase);
        var additions = ValidateRawAdditionRows(rows, existing);
        var entryRows = root.GetProperty("entries").EnumerateArray().ToArray();
        var replacementRows = root.TryGetProperty("replacements", out var replacements) ? replacements.EnumerateArray().ToArray() : [];
        if (entryRows.Length + replacementRows.Length > 4096) throw new InvalidDataException("raw manifest must be explicitly bounded to 4096 entries");
        if (!guardedSource && (replacementRows.Length > 0 || entryRows.Any(e => ReadRawStringRefs(e).Length > 0)))
            throw new InvalidDataException("string fixups and replacements require source.pvf_sha256");
        var pool = Pvf110NamePool.FromReader(r);
        var planned = new Dictionary<int, string>();
        for (int i = 0; i < additions.Count; i++)
            additions[i] = additions[i] with { Content = ApplyRawStringRefs(additions[i].Content, ReadRawStringRefs(entryRows[i]), r.Utf8Pool, r.Utf16Pool, pool, planned) };
        var edits = new Dictionary<int, byte[]>();
        var paths = r.Entries.ToDictionary(e => r.FilePath(e), StringComparer.OrdinalIgnoreCase);
        foreach (var row in replacementRows)
        {
            string path = row.GetProperty("path").GetString()!.Replace('\\', '/');
            if (!paths.TryGetValue(path, out var original) || original.DataType != 1 || !existing.Remove(path))
                throw new InvalidDataException("missing, non-type-1 or duplicate raw replacement: " + path);
            string before = Convert.ToHexString(SHA256.HashData(r.ReadEntry(original))).ToLowerInvariant();
            if (!before.Equals(row.GetProperty("before_sha256").GetString(), StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("raw replacement before SHA-256 mismatch: " + path);
            // Reuse the same path/file/type/content guard; replacement ownership
            // is proved by the live entry lookup and its explicit before hash.
            var raw = ValidateRawAdditionRows([new RawAdditionRow(path, row.GetProperty("file").GetString()!,
                row.GetProperty("data_type").GetInt32(), row.GetProperty("expected_sha256").GetString()!)],
                new HashSet<string>(StringComparer.OrdinalIgnoreCase))[0];
            edits.Add(original.Index, ApplyRawStringRefs(raw.Content, ReadRawStringRefs(row), r.Utf8Pool, r.Utf16Pool, pool, planned));
        }
        foreach (var (magic, text) in planned)
            Console.WriteLine(JsonSerializer.Serialize(new { literal = text, index = magic, reused_original_pool = ((uint)magic & 1) == 0 ? ((uint)magic >> 1) < r.Utf8Pool.Length : ((uint)magic & ~1u) < r.Utf16Pool.Length }));
        foreach (var a in additions) Console.WriteLine(JsonSerializer.Serialize(new { path = a.Path, final_sha256 = Convert.ToHexString(SHA256.HashData(a.Content)).ToLowerInvariant(), addition = true }));
        foreach (var (index, body) in edits) Console.WriteLine(JsonSerializer.Serialize(new { path = r.FilePath(r.Entries[index]), final_sha256 = Convert.ToHexString(SHA256.HashData(body)).ToLowerInvariant(), addition = false }));
        if (checkOnly)
        {
            Console.WriteLine($"add-raw-manifest check ok: files={additions.Count} replacements={edits.Count} literals={planned.Count} appended={pool.AppendedCount} utf8_before={r.Utf8Pool.Length} utf16_before={r.Utf16Pool.Length}; no archive output");
            return 0;
        }
        string pvfOut = System.IO.Path.GetFullPath(System.IO.Path.Combine(outDir, "Script.pvf"));
        string skOut = System.IO.Path.GetFullPath(System.IO.Path.Combine(outDir, "sk.dat"));
        if (pvfOut.Equals(System.IO.Path.GetFullPath(PvfPath), StringComparison.OrdinalIgnoreCase) ||
            (SkdatPath != null && skOut.Equals(SkdatPath, StringComparison.OrdinalIgnoreCase)))
            throw new InvalidDataException("raw additions output cannot replace live inputs directly");
        if (File.Exists(pvfOut) || File.Exists(skOut)) throw new IOException("raw additions output already exists");
        Directory.CreateDirectory(outDir);
        // Container metadata interns folder/name separately. Registry scripts
        // need the complete archive path as an S06 literal as well.
        foreach (var addition in additions) pool.GetOrAdd(addition.Path);
        bool madePvf = false, madeSk = false;
        try
        {
        byte[] sk;
        using (var stream = new FileStream(pvfOut, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, 1 << 20))
        {
            madePvf = true;
            (_, sk) = Pvf110Rebuilder.RebuildToStream(r, stream, e => edits.TryGetValue(e.Index, out var content) ? content : r.ReadEntry(e),
                new BatchProgressReporter(), e => edits.ContainsKey(e.Index), additions, Pvf110RebuildOptions.Default, pool);
        }
        using (var keyFile = new FileStream(skOut, FileMode.CreateNew, FileAccess.Write, FileShare.None))
        {
            madeSk = true;
            keyFile.Write(sk);
        }
        var verify = Pvf110Reader.OpenPvf(pvfOut, skOut, ClientExePath);
        if (verify.Entries.Count != archive.Count + additions.Count || verify.Header.GroupCount != r.Header.GroupCount + 1)
            throw new InvalidDataException("raw additions entry/group count mismatch");
        verify.PathMemoEnabled = true;
        if (verify.Utf8Pool.Length < r.Utf8Pool.Length || verify.Utf16Pool.Length < r.Utf16Pool.Length ||
            !verify.Utf8Pool.AsSpan(0, r.Utf8Pool.Length).SequenceEqual(r.Utf8Pool) ||
            !verify.Utf16Pool.AsSpan(0, r.Utf16Pool.Length).SequenceEqual(r.Utf16Pool))
            throw new InvalidDataException("raw additions changed the original name-pool prefix");
        foreach (var (magic, text) in planned)
            if (StrictRawLiteral(verify.Utf8Pool, verify.Utf16Pool, magic) != text)
                throw new InvalidDataException("raw literal semantic readback mismatch");
        var verifiedPaths = verify.Entries.ToDictionary(e => verify.FilePath(e), StringComparer.OrdinalIgnoreCase);
        foreach (var a in additions)
        {
            if (!verifiedPaths.TryGetValue(a.Path, out var entry) || entry.DataType != a.DataType ||
                !verify.ReadEntry(entry).AsSpan().SequenceEqual(a.Content))
                throw new InvalidDataException("raw additions path/type/content readback mismatch: " + a.Path);
        }
        // The same four validation contracts as the legacy Add: counts, new
        // path/type/content, preserved old path identity, preserved old bytes.
        var touched = edits.Keys.Select(i => r.Entries[i].ChunkIndex).ToHashSet();
        for (int i = 0; i < archive.Count; i++)
        {
            var original = r.Entries[i];
            var rebuilt = verify.Entries[i];
            if (!string.Equals(verify.FilePath(rebuilt), archive.FilePath(i), StringComparison.Ordinal) ||
                rebuilt.NameOffset != original.NameOffset || rebuilt.PathOffset != original.PathOffset ||
                rebuilt.DataType != original.DataType || rebuilt.ChunkIndex != original.ChunkIndex ||
                (!touched.Contains(original.ChunkIndex) && rebuilt.DataOffset != original.DataOffset) ||
                rebuilt.DataSize != (edits.TryGetValue(i, out var edited) ? edited.Length : original.DataSize))
                throw new InvalidDataException("raw additions changed existing entry identity/layout: " + archive.FilePath(i));
        }
        // Untouched groups retain their encrypted bytes. In edited groups,
        // compare every original entry against its declared candidate or old
        // body. Decode once per group to stay within the bounded reader cache.
        var grouped = r.Entries.GroupBy(e => e.ChunkIndex).ToDictionary(g => g.Key, g => g.ToArray());
        for (int group = 0; group < r.Groups.Count; group++)
        {
            if (touched.Contains(group))
            {
                byte[] oldBody = r.GroupData(group), newBody = verify.GroupData(group);
                foreach (var old in grouped[group])
                {
                    var current = verify.Entries[old.Index];
                    ReadOnlySpan<byte> expected = edits.TryGetValue(old.Index, out var content) ? content : oldBody.AsSpan(old.DataOffset, old.DataSize);
                    if (!expected.SequenceEqual(newBody.AsSpan(current.DataOffset, current.DataSize)))
                        throw new InvalidDataException("raw additions changed an undeclared existing body: " + r.FilePath(old));
                }
            }
            else
            {
                int oldStart = group == 0 ? 0 : r.Groups[group - 1].cumulative;
                int newStart = group == 0 ? 0 : verify.Groups[group - 1].cumulative;
                int oldSize = r.Groups[group].cumulative - oldStart;
                int newSize = verify.Groups[group].cumulative - newStart;
                if (oldSize != newSize || r.Groups[group].original != verify.Groups[group].original ||
                    !r.Stream.AsSpan(r.Layout.BodyOffset + oldStart, oldSize).SequenceEqual(verify.Stream.AsSpan(verify.Layout.BodyOffset + newStart, newSize)))
                    throw new InvalidDataException("raw additions changed an untouched encrypted group: " + group);
            }
        }
        Console.WriteLine($"add-raw-manifest done: files={additions.Count} verified={additions.Count} replacements={edits.Count} existing_preserved={archive.Count - edits.Count} old_pool_prefix=identical");
        Console.WriteLine($"output={pvfOut} sk.dat={skOut} unchanged={sk.AsSpan().SequenceEqual(r.SkDatBytes)}");
        return 0;
        }
        catch
        {
            foreach ((string path, bool made) in new[] { (skOut, madeSk), (pvfOut, madePvf) })
                if (made)
                    try { File.Delete(path); }
                    catch (IOException error) { Console.Error.WriteLine($"Failed temporary output cleanup: {path}: {error.Message}"); }
                    catch (UnauthorizedAccessException error) { Console.Error.WriteLine($"Failed temporary output cleanup: {path}: {error.Message}"); }
            throw;
        }
    }

    private static int AddRawManifestTest()
    {
        string taskTemp = System.IO.Path.Combine(System.IO.Path.GetTempPath(), "pvf-raw-add-test-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(taskTemp);
        try
        {
            string file = System.IO.Path.Combine(taskTemp, "selected.mob");
            byte[] raw = [0, 100, 0, 0, 0]; File.WriteAllBytes(file, raw);
            string hash = Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant();
            var good = new RawAdditionRow("monster/test/new.mob", file, 1, hash);
            var existing = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            if (ValidateRawAdditionRows([good], existing).Count != 1) throw new Exception("valid raw rejected");
            int rejected = 0;
            void Reject(RawAdditionRow[] rows, HashSet<string>? targets = null)
            {
                try { ValidateRawAdditionRows(rows, targets ?? existing); }
                catch (InvalidDataException) { rejected++; return; }
                throw new Exception("invalid raw addition accepted");
            }
            Reject([good with { DataType = 2 }]);
            Reject([good, good with { Path = "MONSTER/test/NEW.mob" }]);
            Reject([good], new HashSet<string>([good.Path], StringComparer.OrdinalIgnoreCase));
            Reject([good with { ExpectedSha256 = new string('0', 64) }]);
            Reject([good with { Path = "../outside.mob" }]);
            Reject([good with { File = System.IO.Path.Combine(taskTemp, "Script.pvf") }]);
            byte[] utf8 = Encoding.UTF8.GetBytes("old8\0"), utf16 = Encoding.Unicode.GetBytes("old16\0");
            byte[] StringCell(byte tag, int magic) => new[] { tag }.Concat(BitConverter.GetBytes(magic)).ToArray();
            byte[] original = StringCell(6, 1);
            var newRef = new RawStringRef(0, Convert.ToHexString(original), "old16", "Action/private.act", 6);
            var pool = new Pvf110NamePool(new byte[8], utf8, utf16);
            var planned = new Dictionary<int, string>();
            byte[] changed = ApplyRawStringRefs(original, [newRef], utf8, utf16, pool, planned);
            int magic = BitConverter.ToInt32(changed, 1);
            if (magic != (utf16.Length | 1) || pool.AppendedCount != 1 || original[1] != 1)
                throw new Exception("guarded new literal index/input preservation failed");
            _ = ApplyRawStringRefs(original, [newRef], utf8, utf16, pool, planned);
            _ = ApplyRawStringRefs(original, [newRef with { Literal = "old8" }], utf8, utf16, pool, planned);
            byte[] reused = ApplyRawStringRefs(original, [newRef with { Literal = "old16" }], utf8, utf16, pool, planned);
            if (pool.AppendedCount != 1 || BitConverter.ToInt32(reused, 1) != 1 || !changed.AsSpan().SequenceEqual(ApplyRawStringRefs(original, [newRef], utf8, utf16, pool, planned)))
                throw new Exception("duplicate/reused literal changed old indices");
            var (after8, after16) = pool.Pools;
            if (!after8.AsSpan().SequenceEqual(utf8) || !after16.AsSpan(0, utf16.Length).SequenceEqual(utf16) || StrictRawLiteral(after8, after16, magic) != newRef.Literal)
                throw new Exception("literal pool prefix/readback failed");
            int stringRejected = 0;
            void RejectString(Action action)
            {
                try { action(); }
                catch (InvalidDataException) { stringRejected++; return; }
                throw new Exception("invalid raw literal/ref accepted");
            }
            RejectString(() => ApplyRawStringRefs(original, [newRef with { ExpectedHex = "0600000000" }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { ExpectedLiteral = "wrong" }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef, newRef], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Cell = -1 }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Cell = 1 }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Type = 3 }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Literal = "" }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Literal = "bad\0suffix" }], utf8, utf16, pool, planned));
            RejectString(() => ApplyRawStringRefs(original, [newRef with { Literal = "\uD800" }], utf8, utf16, pool, planned));
            foreach (byte tag in new byte[] { 3, 6, 8 })
                RejectString(() => ValidateRawReferences(StringCell(tag, int.MaxValue), utf8, utf16, planned));
            RejectString(() => ValidateRawReferences(StringCell(6, -1), utf8, utf16, planned));
            RejectString(() => StrictRawLiteral([1], [], 0));
            RejectString(() => StrictRawLiteral([], [65, 0], 1));
            RejectString(() => StrictRawLiteral([255, 0], [], 0));
            RejectString(() => StrictRawLiteral([], [0, 216, 0, 0], 1));
            if (pool.AppendedCount != 1 || !original.AsSpan().SequenceEqual(StringCell(6, 1))) throw new Exception("failed guards changed input/pool");
            RawStringRebuildSyntheticTest();
            Console.WriteLine($"add-raw-manifest offline test ok: valid=1 rejected={rejected} literal_valid=4 literal_rejected={stringRejected}; duplicate literals reuse, old indices/prefix preserved; no archive input/output");
            return 0;
        }
        finally { File.Delete(System.IO.Path.Combine(taskTemp, "selected.mob")); Directory.Delete(taskTemp); }
    }
}
