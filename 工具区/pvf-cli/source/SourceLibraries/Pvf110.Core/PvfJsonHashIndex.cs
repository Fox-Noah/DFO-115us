using System.Security.Cryptography;
using System.Text.Json;
using System.Text;

namespace Pvf110.Core;

public static partial class PvfJsonRecords
{
    /// <summary>Aggregate raw content identity, independent of compressed position and name-pool content.</summary>
    public static bool WriteHashIndex(PvfArchive archive, Stream output, string requestedPrefix, TextWriter diagnostics)
    {
        string prefix = NormalizeArchivePath(requestedPrefix.Trim());
        if (prefix.Length == 0 || prefix.Split('/').Any(part => part is "." or ".."))
        {
            WriteError(output, "@hash-index " + requestedPrefix, "invalid_prefix");
            return false;
        }
        prefix += "/";
        try
        {
            var paths = new Dictionary<int, string>();
            for (int i = 0; i < archive.Count; i++)
            {
                string path = NormalizeArchivePath(archive.FilePath(i));
                if (path.StartsWith(prefix, StringComparison.Ordinal)) paths.Add(i, path);
            }
            using var row = new MemoryStream();
            using (var writer = new Utf8JsonWriter(row))
            {
                writer.WriteStartObject();
                writer.WriteString("op", "hash-index");
                writer.WriteString("prefix", prefix);
                writer.WriteString("source_format", archive.FormatName);
                writer.WriteString("name_pool_sha256", NamePoolHash(archive));
                writer.WriteNumber("count", paths.Count);
                writer.WriteStartArray("entries");
                void WriteEntry(int i, ReadOnlySpan<byte> body)
                {
                    writer.WriteStartObject();
                    writer.WriteString("path", paths[i]);
                    writer.WriteNumber("data_type", archive.DataType(i));
                    writer.WriteNumber("size", body.Length);
                    writer.WriteString("body_sha256", Convert.ToHexString(SHA256.HashData(body)).ToLowerInvariant());
                    writer.WriteString("string_refs_sha256", StringRefsHash(archive, i, body));
                    writer.WriteEndObject();
                }
                if (archive.Pvf110 is { } p)
                {
                    foreach (var group in paths.Keys.GroupBy(i => p.Entries[i].ChunkIndex))
                    {
                        byte[] body = p.GroupData(group.Key);
                        foreach (int i in group)
                        {
                            var entry = p.Entries[i];
                            WriteEntry(i, body.AsSpan(entry.DataOffset, entry.DataSize));
                        }
                    }
                }
                else if (archive.Nkpi is { } n)
                {
                    foreach (var group in paths.Keys.GroupBy(i => n.Entries[i].ChunkIndex))
                    {
                        byte[] body = n.GroupData(group.Key);
                        foreach (int i in group)
                        {
                            var entry = n.Entries[i];
                            WriteEntry(i, body.AsSpan(entry.DataOffset, entry.DataSize));
                        }
                    }
                }
                else
                    foreach (int i in paths.Keys) WriteEntry(i, archive.ReadEntry(i));
                writer.WriteEndArray();
                writer.WriteEndObject();
                writer.Flush();
            }
            row.WriteTo(output);
            output.WriteByte(10);
            return true;
        }
        catch (Exception ex)
        {
            diagnostics.WriteLine($"hash-index {prefix}: {ex.Message}");
            WriteError(output, "@hash-index " + requestedPrefix, "read_failed");
            return false;
        }
    }

    private static string? StringRefsHash(PvfArchive archive, int index, ReadOnlySpan<byte> body)
    {
        if (archive.DataType(index) != 1) return null;
        int start = archive.Classic != null ? 2 : 0;
        if (body.Length < start || (body.Length - start) % 5 != 0) return null;
        using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
        void Append(byte type, string value)
        {
            byte[] encoded = Encoding.UTF8.GetBytes(value);
            hash.AppendData(new[] { type });
            hash.AppendData(BitConverter.GetBytes(encoded.Length));
            hash.AppendData(encoded);
        }
        for (int off = start; off < body.Length; off += 5)
        {
            byte sourceType = body[off];
            byte type = archive.Classic != null ? ClassicViewAdapter.ClassicToTokenTag(sourceType) : sourceType;
            int value = BitConverter.ToInt32(body.Slice(off + 1, 4));
            if (type is 3 or 6 || (archive.Classic == null && type is 5 or 7 or 8))
                Append(type, archive.Compiled.Resolve(value));
            else if (archive.Classic != null && type is 5 or 7 or 9)
            {
                string text = archive.Compiled.Resolve(value);
                Append(type, text);
                if (type == 9 && off >= start + 5 && body[off - 5] == 9)
                {
                    int linkIndex = BitConverter.ToInt32(body.Slice(off - 4, 4));
                    var link = archive.Classic.ResolveLink(linkIndex, text);
                    Append(type, link.Path);
                    Append(type, link.Text ?? "key_not_found");
                }
            }
        }
        return Convert.ToHexString(hash.GetHashAndReset()).ToLowerInvariant();
    }

    private static string NamePoolHash(PvfArchive archive)
    {
        byte[] utf8, utf16;
        if (archive.Pvf110 is { } p) { utf8 = p.Utf8Pool; utf16 = p.Utf16Pool; }
        else if (archive.Nkpi is { } n) { utf8 = n.Utf8Pool; utf16 = n.Utf16Pool; }
        else
        {
            int index = archive.Classic!.Entries.FindIndex(e => e.Path.Equals("stringtable.bin", StringComparison.OrdinalIgnoreCase));
            return Convert.ToHexString(SHA256.HashData(archive.ReadEntry(index))).ToLowerInvariant();
        }
        using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
        hash.AppendData(BitConverter.GetBytes(utf8.Length));
        hash.AppendData(utf8);
        hash.AppendData(BitConverter.GetBytes(utf16.Length));
        hash.AppendData(utf16);
        return Convert.ToHexString(hash.GetHashAndReset()).ToLowerInvariant();
    }
}
