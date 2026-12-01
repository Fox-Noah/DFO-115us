using System.Text;

namespace Pvf110.Core;

/// <summary>
/// Read-only GUID-header PVF reader. The file-tree layout and crypto are the
/// same as PvfGroup's classic branch; entry bodies are read only on demand.
/// </summary>
public sealed class ClassicPvfReader : IPvfNamePool, IDisposable
{
    private readonly FileStream _source;
    private byte[] _stringTable = Array.Empty<byte>();
    private string[]? _linkPaths;
    private readonly Dictionary<string, Dictionary<string, string>> _links = new(StringComparer.OrdinalIgnoreCase);

    public string Guid { get; private set; } = "";
    public int Version { get; private set; }
    public int TreeLength { get; private set; }
    public uint TreeChecksum { get; private set; }
    public long BodyOffset { get; private set; }
    public Encoding TextEncoding { get; }
    public List<ClassicPvfEntry> Entries { get; } = new();
    public int StringCount { get; private set; }

    // Classic payloads contain string-table IDs, not NKPI pool offsets.
    // Pvf110Compiled's classic constructor resolves them explicitly.
    public byte[] Utf8Pool => Array.Empty<byte>();
    public byte[] Utf16Pool => Array.Empty<byte>();

    private ClassicPvfReader(FileStream source, Encoding encoding)
    {
        _source = source;
        TextEncoding = encoding;
    }

    public static bool IsClassicFile(string path)
    {
        using var source = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read);
        if (source.Length < 56) return false;
        Span<byte> header = stackalloc byte[56];
        source.ReadExactly(header);
        return BitConverter.ToInt32(header) == 36 &&
            System.Guid.TryParseExact(Encoding.ASCII.GetString(header.Slice(4, 36)), "D", out _);
    }

    public static ClassicPvfReader OpenFile(string path, Encoding? encoding = null)
    {
        Encoding.RegisterProvider(CodePagesEncodingProvider.Instance);
        var source = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read);
        try
        {
            var reader = new ClassicPvfReader(source, encoding ?? Encoding.GetEncoding(949));
            reader.Load();
            return reader;
        }
        catch
        {
            source.Dispose();
            throw;
        }
    }

    private void Load()
    {
        using var input = new BinaryReader(_source, Encoding.ASCII, leaveOpen: true);
        int guidLength = input.ReadInt32();
        if (guidLength != 36) throw new InvalidDataException("classic PVF requires a GUID header");
        Guid = Encoding.ASCII.GetString(input.ReadBytes(guidLength));
        if (!System.Guid.TryParseExact(Guid, "D", out _)) throw new InvalidDataException("invalid classic PVF GUID");
        Version = input.ReadInt32();
        TreeLength = input.ReadInt32();
        TreeChecksum = input.ReadUInt32();
        int count = input.ReadInt32();
        BodyOffset = input.BaseStream.Position + TreeLength;
        if (count < 1 || TreeLength < 0 || (TreeLength & 3) != 0 ||
            TreeLength < (long)count * 20 || BodyOffset > _source.Length)
            throw new InvalidDataException("classic PVF file-tree bounds are invalid");
        byte[] encrypted = new byte[TreeLength];
        _source.ReadExactly(encrypted);
        byte[] tree = PvfAlgorithmHelper.DecryptionPvf(encrypted, TreeLength, TreeChecksum);
        if (PvfAlgorithmHelper.CreateBuffKey(tree, TreeLength, (uint)count) != TreeChecksum)
            throw new InvalidDataException("classic PVF file-tree checksum mismatch");
        using var items = new BinaryReader(new MemoryStream(tree), Encoding.ASCII);
        for (int i = 0; i < count; i++)
        {
            if (items.BaseStream.Length - items.BaseStream.Position < 20)
                throw new InvalidDataException($"truncated classic PVF file-tree entry {i}");
            uint nameChecksum = items.ReadUInt32();
            int nameLength = items.ReadInt32();
            if (nameLength < 1 || nameLength > items.BaseStream.Length - items.BaseStream.Position - 12)
                throw new InvalidDataException($"invalid classic PVF path length at entry {i}");
            string entryPath = TextEncoding.GetString(items.ReadBytes(nameLength)).Replace('\\', '/').Trim('/');
            int size = items.ReadInt32();
            uint checksum = items.ReadUInt32();
            int offset = items.ReadInt32();
            long blockLength = ((long)size + 3) & ~3L;
            if (size < 0 || offset < 0 || BodyOffset + offset + blockLength > _source.Length)
                throw new InvalidDataException($"invalid classic PVF body bounds: {entryPath}");
            Entries.Add(new ClassicPvfEntry(entryPath, nameChecksum, size, checksum, BodyOffset + offset));
        }
        int stringTableIndex = FindEntry("stringtable.bin");
        if (stringTableIndex < 0) throw new InvalidDataException("classic PVF has no stringtable.bin");
        _stringTable = ReadEntry(Entries[stringTableIndex]);
        if (_stringTable.Length < 8) throw new InvalidDataException("truncated classic stringtable.bin");
        StringCount = BitConverter.ToInt32(_stringTable, 0);
        if (StringCount < 0 || 8L + 4L * StringCount > _stringTable.Length)
            throw new InvalidDataException("invalid classic string-table count");
        int previous = checked((StringCount + 1) * 4);
        for (int i = 0; i <= StringCount; i++)
        {
            int offset = BitConverter.ToInt32(_stringTable, 4 + i * 4);
            if (offset < previous || 4L + offset > _stringTable.Length)
                throw new InvalidDataException($"invalid classic string-table offset {i}");
            previous = offset;
        }
    }

    public int FindEntry(string path)
        => Entries.FindIndex(entry => entry.Path.Equals(path.Replace('\\', '/').Trim('/'), StringComparison.OrdinalIgnoreCase));

    public string ResolveString(int id)
    {
        if ((uint)id >= (uint)StringCount) throw new InvalidDataException($"classic string-table ID out of bounds: {id}");
        int start = BitConverter.ToInt32(_stringTable, 4 + id * 4);
        int end = BitConverter.ToInt32(_stringTable, 8 + id * 4);
        return TextEncoding.GetString(_stringTable, start + 4, end - start).TrimEnd('\0');
    }

    public int DataType(ClassicPvfEntry entry)
    {
        if (entry.CachedType != 0) return entry.CachedType;
        if (entry.Size < 2) return entry.CachedType = 3;
        byte[] head = new byte[4];
        _source.Position = entry.Offset;
        _source.ReadExactly(head);
        byte[] plain = PvfAlgorithmHelper.DecryptionPvf(head, 4, entry.Checksum);
        return entry.CachedType = BitConverter.ToUInt16(plain) == ClassicViewAdapter.ClassicMagic ? 1 : 3;
    }

    public byte[] ReadEntry(ClassicPvfEntry entry)
    {
        int blockLength = checked((int)(((long)entry.Size + 3) & ~3L));
        if (blockLength == 0) return Array.Empty<byte>();
        byte[] encrypted = new byte[blockLength];
        _source.Position = entry.Offset;
        _source.ReadExactly(encrypted);
        byte[] plain = PvfAlgorithmHelper.DecryptionPvf(encrypted, blockLength, entry.Checksum);
        if (PvfAlgorithmHelper.CreateBuffKey(plain, blockLength, entry.NameChecksum) != entry.Checksum)
            throw new InvalidDataException($"classic PVF entry checksum mismatch: {entry.Path}");
        return plain[..entry.Size];
    }

    /// <summary>Classic StringLinkIndex is an ordinal in n_string.lst, followed by a StringLink key.</summary>
    public (string Path, string? Text) ResolveLink(int index, string key)
    {
        if (_linkPaths == null)
        {
            int listIndex = FindEntry("n_string.lst");
            if (listIndex < 0) throw new InvalidDataException("classic PVF has no n_string.lst");
            byte[] list = ReadEntry(Entries[listIndex]);
            if (list.Length < 2 || BitConverter.ToUInt16(list) != ClassicViewAdapter.ClassicMagic || (list.Length - 2) % 10 != 0)
                throw new InvalidDataException("invalid classic n_string.lst");
            _linkPaths = new string[(list.Length - 2) / 10];
            for (int i = 0; i < _linkPaths.Length; i++)
                _linkPaths[i] = ResolveString(BitConverter.ToInt32(list, 2 + i * 10 + 6)).Replace('\\', '/').Trim('/');
        }
        if ((uint)index >= (uint)_linkPaths.Length) throw new InvalidDataException($"classic string-link index out of bounds: {index}");
        string path = _linkPaths[index];
        if (!_links.TryGetValue(path, out var values))
        {
            int entryIndex = FindEntry(path);
            if (entryIndex < 0) throw new InvalidDataException($"classic string-link file missing: {path}");
            string content = TextEncoding.GetString(ReadEntry(Entries[entryIndex])).TrimEnd('\0');
            values = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (string line in content.Split(new[] { '\r', '\n' }, StringSplitOptions.RemoveEmptyEntries))
            {
                int separator = line.IndexOf('>');
                if (separator > 0 && !line.StartsWith("//", StringComparison.Ordinal))
                    values.TryAdd(line[..separator], line[(separator + 1)..]);
            }
            _links.Add(path, values);
        }
        return (path, values.TryGetValue(key, out string? text) ? text : null);
    }

    public void Dispose() => _source.Dispose();
}

public sealed record ClassicPvfEntry(string Path, uint NameChecksum, int Size, uint Checksum, long Offset)
{
    internal int CachedType { get; set; }
}
