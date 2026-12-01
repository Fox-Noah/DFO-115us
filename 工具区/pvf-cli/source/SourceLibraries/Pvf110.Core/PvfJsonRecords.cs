using System.Text;
using System.Text.Json;

namespace Pvf110.Core;

/// <summary>Typed-cell NDJSON for exact paths; no decoded directory tree is produced.</summary>
public static partial class PvfJsonRecords
{
    public static int Serve(PvfArchive archive, Stream inputStream, Stream output, TextWriter diagnostics)
    {
        var lookup = new Dictionary<string, int>(archive.Count, StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < archive.Count; i++)
            lookup.TryAdd(NormalizeArchivePath(archive.FilePath(i)), i);
        using var input = new StreamReader(inputStream, new UTF8Encoding(false), leaveOpen: true);
        while (input.ReadLine() is { } line)
        {
            if (line.StartsWith("@hash-index ", StringComparison.Ordinal))
            {
                WriteHashIndex(archive, output, line[12..], diagnostics);
                output.Flush();
                continue;
            }
            string path = NormalizeArchivePath(line.Trim());
            while (path.Contains("//", StringComparison.Ordinal))
                path = path.Replace("//", "/", StringComparison.Ordinal);
            if (path.Length == 0 || path.Split('/').Any(part => part is "." or ".."))
                WriteError(output, path, "invalid_path");
            else if (!lookup.TryGetValue(path, out int index))
                WriteError(output, path, "not_found");
            else
                WriteRecord(archive, output, path, index, diagnostics);
            output.Flush();
        }
        return 0;
    }

    private static string NormalizeArchivePath(string path)
        => path.Replace('\\', '/').Trim('/').ToLowerInvariant();

    public static bool WriteRecord(PvfArchive archive, Stream output, string path, int index, TextWriter diagnostics)
    {
        int dataType = archive.DataType(index);
        bool binaryAni = archive.Classic != null && path.EndsWith(".ani", StringComparison.OrdinalIgnoreCase) && dataType != 1;
        if (dataType != 1 && !binaryAni)
        {
            WriteError(output, path, "unsupported_type", dataType);
            return false;
        }
        try
        {
            byte[] body = archive.ReadEntry(index);
            if (binaryAni)
            {
                WriteBinaryAniRecord(output, path, body, ClassicBinaryAni.Decode(body));
                return true;
            }
            int cellStart = archive.Classic != null ? 2 : 0;
            if (body.Length < cellStart || (body.Length - cellStart) % 5 != 0 ||
                (archive.Classic != null && BitConverter.ToUInt16(body) != ClassicViewAdapter.ClassicMagic))
            {
                WriteError(output, path, "invalid_type1_cells", dataType);
                return false;
            }
            using var row = new MemoryStream();
            using (var writer = new Utf8JsonWriter(row))
            {
                writer.WriteStartObject();
                writer.WriteString("path", path);
                writer.WriteNumber("data_type", dataType);
                writer.WriteNumber("size", body.Length);
                writer.WriteString("body_sha256", Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(body)).ToLowerInvariant());
                if (archive.Classic != null)
                {
                    writer.WriteString("source_format", "ClassicPvf");
                    writer.WriteString("value_encoding", "classic_string_id");
                }
                writer.WriteStartArray("cells");
                for (int off = cellStart; off < body.Length; off += 5)
                {
                    byte sourceType = body[off];
                    byte type = archive.Classic != null ? ClassicViewAdapter.ClassicToTokenTag(sourceType) : sourceType;
                    int value = BitConverter.ToInt32(body, off + 1);
                    writer.WriteStartObject();
                    writer.WriteNumber("type", type);
                    writer.WriteNumber("value", value);
                    if (archive.Classic != null) writer.WriteNumber("source_type", sourceType);
                    if (type is 3 or 6 || (archive.Classic == null && type is 5 or 7)) writer.WriteString("text", archive.Compiled.Resolve(value));
                    else if (type == 8 && archive.Classic != null) writer.WriteNumber("link_index", value);
                    else if (archive.Classic != null && type is 5 or 7 or 9)
                    {
                        string text = archive.Compiled.Resolve(value);
                        writer.WriteString(type == 9 ? "reference" : "text", text);
                        if (type == 9 && off >= cellStart + 5 && body[off - 5] == 9)
                        {
                            int linkIndex = BitConverter.ToInt32(body, off - 4);
                            var link = archive.Classic.ResolveLink(linkIndex, text);
                            writer.WriteNumber("link_index", linkIndex);
                            writer.WriteString("string_source", link.Path);
                            if (link.Text != null) writer.WriteString("text", link.Text);
                            else writer.WriteString("link_error", "key_not_found");
                        }
                    }
                    else if (type == 8) writer.WriteString("reference", archive.Compiled.Resolve(value));
                    else if (type == 2)
                    {
                        float number = BitConverter.Int32BitsToSingle(value);
                        if (float.IsFinite(number)) writer.WriteNumber("number", number);
                    }
                    writer.WriteEndObject();
                }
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
            // Decode errors are per-entry failures.  Diagnostics never
            // contaminate stdout, which is a machine-readable stream.
            diagnostics.WriteLine($"json-records {path}: {ex.Message}");
            WriteError(output, path, "read_failed", dataType);
            return false;
        }
    }

    private static void WriteBinaryAniRecord(Stream output, string path, byte[] body, ClassicBinaryAni ani)
    {
        using var row = new MemoryStream();
        using (var writer = new Utf8JsonWriter(row))
        {
            writer.WriteStartObject();
            writer.WriteString("path", path);
            writer.WriteNumber("data_type", 3);
            writer.WriteNumber("size", body.Length);
            writer.WriteString("body_sha256", Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(body)).ToLowerInvariant());
            writer.WriteString("source_format", "ClassicBinaryAni");
            writer.WriteString("value_encoding", "inline_strings");
            writer.WriteNumber("frame_count", ani.FrameCount);
            writer.WriteNumber("consumed_bytes", ani.ConsumedBytes);
            writer.WriteNumber("padding_bytes", ani.PaddingBytes);
            writer.WriteStartArray("runtime_unhandled_fields");
            foreach (string field in ani.RuntimeUnhandledFields) writer.WriteStringValue(field);
            writer.WriteEndArray();
            writer.WriteStartArray("cells");
            foreach (var cell in ani.Cells)
            {
                writer.WriteStartObject();
                writer.WriteNumber("type", cell.Type);
                writer.WriteNumber("value", cell.Value);
                if (cell.Text != null) writer.WriteString("text", cell.Text);
                if (cell.Type == 2) writer.WriteNumber("number", BitConverter.Int32BitsToSingle(cell.Value));
                writer.WriteEndObject();
            }
            writer.WriteEndArray();
            writer.WriteEndObject();
            writer.Flush();
        }
        row.WriteTo(output);
        output.WriteByte(10);
    }

    public static void WriteError(Stream output, string path, string error, int? dataType = null)
    {
        using (var writer = new Utf8JsonWriter(output))
        {
            writer.WriteStartObject();
            writer.WriteString("path", path);
            if (dataType.HasValue) writer.WriteNumber("data_type", dataType.Value);
            writer.WriteString("error", error);
            writer.WriteEndObject();
            writer.Flush();
        }
        output.WriteByte(10);
    }

}
