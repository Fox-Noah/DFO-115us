using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace Pvf110.Cli;

internal static partial class Program
{
    // Read only explicit keys; the backing table is never exported in full.
    private static int SelectStringKeys(string requestPath)
    {        var requests = JsonSerializer.Deserialize<Dictionary<string, string[]>>(
            File.ReadAllText(requestPath)) ?? throw new InvalidDataException("empty key request");
        if (requests.Count == 0 || requests.Sum(r => r.Value.Length) is < 1 or > 4096)
            throw new InvalidDataException("explicit, bounded string keys required");
        var archive = Open();
        var wanted = requests.ToDictionary(r => NormalizeArchivePath(r.Key), r => r.Value,
            StringComparer.OrdinalIgnoreCase);
        var indices = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i);
            if (wanted.ContainsKey(path)) indices[path] = i;
        }
        int failures = 0;
        foreach (var (path, keys) in wanted)
        {
            if (!path.EndsWith(".str", StringComparison.Ordinal) ||
                path.Split('/').Any(p => p is "" or "." or "..") || !indices.TryGetValue(path, out int index))
                throw new InvalidDataException("explicit string table absent or invalid: " + path);
            if (keys.Distinct(StringComparer.Ordinal).Count() != keys.Length ||
                keys.Any(k => k.Length == 0 || k.IndexOfAny(['\r', '\n', '\t', '>']) >= 0))
                throw new InvalidDataException("duplicate or invalid selected key");
            byte[] body = archive.ReadEntry(index);
            var selected = keys.ToHashSet(StringComparer.Ordinal);
            var values = new Dictionary<string, string>(StringComparer.Ordinal);
            var ambiguous = new HashSet<string>(StringComparer.Ordinal);
            using var reader = new StreamReader(new MemoryStream(body, false),
                new UnicodeEncoding(false, false, true), true);
            while (reader.ReadLine() is { } line)
            {
                int separator = line.IndexOf('>');
                if (separator < 1) continue;
                string key = line[..separator];
                if (!selected.Contains(key)) continue;
                string value = line[(separator + 1)..];
                if (values.TryGetValue(key, out string? old) && old != value) ambiguous.Add(key);
                else values[key] = value;
            }
            foreach (string key in ambiguous) values.Remove(key);
            string[] missing = keys.Where(k => !values.ContainsKey(k)).ToArray();
            failures += missing.Length;
            Console.WriteLine(JsonSerializer.Serialize(new {
                path, body_sha256 = Convert.ToHexString(SHA256.HashData(body)).ToLowerInvariant(),
                requested_keys = keys, values, missing_keys = missing,
                ambiguous_keys = ambiguous.Order(StringComparer.Ordinal).ToArray(),
                scope = "selected keys only; no full string table export"
            }));
        }
        Console.Error.WriteLine($"# select-string-keys: tables={wanted.Count} missing_or_ambiguous={failures}");
        return failures == 0 ? 0 : 1;
    }

    // Reverse lookup inside ONE .str entry: stream lines, report keys whose value
    // contains the text. Bounded hit cap; never writes the table out in full.
    private static int SearchStringKeys(string text, string path, int limit)
    {
        if (string.IsNullOrEmpty(text)) throw new InvalidDataException("empty search text");
        if (!path.EndsWith(".str", StringComparison.Ordinal) ||
            path.Split('/').Any(p => p is "" or "." or ".."))
            throw new InvalidDataException("single explicit .str path required: " + path);
        var archive = Open();
        int index = -1;
        for (int i = 0; i < archive.Count; i++)
        {
            if (string.Equals(archive.FilePath(i), path, StringComparison.OrdinalIgnoreCase))
            {
                index = i;
                break;
            }
        }
        if (index < 0) throw new InvalidDataException("string table absent: " + path);
        byte[] body = archive.ReadEntry(index);
        int hits = 0, total = 0;
        var rows = new List<string>();
        using var reader = new StreamReader(new MemoryStream(body, false),
            new UnicodeEncoding(false, false, true), true);
        while (reader.ReadLine() is { } line)
        {
            int separator = line.IndexOf('>');
            if (separator < 1) continue;
            total++;
            string value = line[(separator + 1)..];
            if (!value.Contains(text, StringComparison.OrdinalIgnoreCase)) continue;
            hits++;
            if (rows.Count < limit)
                rows.Add($"{path}\t{line[..separator]}\t{value}");
        }
        foreach (string row in rows) Console.WriteLine(row);
        Console.Error.WriteLine($"# search-str-keys: table={path} lines={total} hits={hits} reported={rows.Count} cap={limit}");
        return 0;
    }
}
