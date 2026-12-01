using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace Pvf110.Cli;

internal static partial class Program
{
    private static string DecodeNativeLuaText(byte[] body)
    {
        if (body.Length % 2 != 0) throw new InvalidDataException("odd UTF-16LE source length");
        return new UnicodeEncoding(false, false, true).GetString(body).TrimStart('\ufeff');
    }

    // Stream exact native Lua sources through the official archive reader.
    // This is deliberately separate from the typed-cell catalog contract.
    private static int BatchTextRecords(string pathListFile)
    {
        if (string.IsNullOrWhiteSpace(pathListFile) || !File.Exists(pathListFile))
            throw new ArgumentException("batch-text-records requires an exact path list");
        var archive = Open();
        var lookup = Enumerable.Range(0, archive.Count).ToDictionary(
            i => NormalizeArchivePath(archive.FilePath(i)), i => i, StringComparer.OrdinalIgnoreCase);
        var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        int count = 0, failures = 0;
        foreach (string line in File.ReadLines(pathListFile, Encoding.UTF8))
        {
            if (string.IsNullOrWhiteSpace(line) || line.TrimStart().StartsWith('#')) continue;
            string path = NormalizeArchivePath(line.Trim());
            count++;
            try
            {
                if (path.Split('/').Any(x => x is ".." or ".") || !seen.Add(path))
                    throw new InvalidDataException("invalid or duplicate exact path");
                if (!lookup.TryGetValue(path, out int index)) throw new FileNotFoundException("not_found");
                if (archive.DataType(index) != 3 || !path.EndsWith(".lua", StringComparison.OrdinalIgnoreCase))
                    throw new InvalidDataException("requires native type-3 Lua source");
                byte[] body = archive.ReadEntry(index);
                Console.WriteLine(JsonSerializer.Serialize(new {
                    path, data_type = 3, size = body.Length,
                    body_sha256 = Convert.ToHexString(SHA256.HashData(body)).ToLowerInvariant(),
                    text_encoding = "utf-16le", text = DecodeNativeLuaText(body)
                }));
            }
            catch (Exception ex) when (ex is InvalidDataException or FileNotFoundException or DecoderFallbackException)
            {
                failures++;
                Console.WriteLine(JsonSerializer.Serialize(new { path, error = ex.Message }));
            }
        }
        Console.Error.WriteLine($"batch-text-records: selected={count} errors={failures}; no text tree output");
        return failures == 0 ? 0 : 1;
    }

    private static int TextRecordsTest()
    {
        string sample = "local n = 109012901 -- \u602a\u7269\n";
        if (DecodeNativeLuaText(Encoding.Unicode.GetBytes(sample)) != sample) throw new Exception("UTF16 text mismatch");
        int rejected = 0;
        try { DecodeNativeLuaText([0x61]); } catch (InvalidDataException) { rejected++; }
        try { DecodeNativeLuaText([0, 0xd8]); } catch (DecoderFallbackException) { rejected++; }
        if (rejected != 2) throw new Exception("invalid UTF16 accepted");
        Console.WriteLine("text-records-test passed: native UTF16 preserved; odd length and invalid surrogate rejected; no archive input/output");
        return 0;
    }
}
