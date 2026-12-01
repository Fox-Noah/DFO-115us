using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    // Bounded result join: no EQU/STK text or decoded directory tree is exported.
    private static int AvatarNameCrosswalk(string requestPath, string outputPath)
    {
        var requested = JsonSerializer.Deserialize<string[]>(File.ReadAllText(requestPath))
            ?? throw new InvalidDataException("expected explicit appearance keys");
        var wanted = requested.ToHashSet(StringComparer.Ordinal);
        if (wanted.Count == 0) throw new InvalidDataException("empty appearance scope");
        using var archive = Open();
        var avatars = new List<Dictionary<string, object?>>();
        var ids = new HashSet<int>();
        var allAppearanceKeys = new Dictionary<int, string>();
        var packages = new List<Dictionary<string, object?>>();
        var stringTables = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        int equipmentScanned = 0, stackableScanned = 0;

        List<(byte Tag, object? Value)> Tokens(int index) => archive.Compiled.DecodeTokens(archive.ReadEntry(index))
            .Select(x => (x.tag, (object?)x.value)).ToList();
        static List<object?> Field(List<(byte Tag, object? Value)> tokens, string tag)
        {
            int at = tokens.FindIndex(x => x.Tag == 3 && Equals(x.Value, "[" + tag + "]"));
            if (at < 0) return [];
            return tokens.Skip(at + 1).TakeWhile(x => x.Tag != 3).Select(x => x.Value).ToList();
        }
        static string Text(List<(byte Tag, object? Value)> tokens, string tag) =>
            Field(tokens, tag).OfType<string>().FirstOrDefault() ?? "";
        var registered = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i).Replace('\\', '/');
            if (!(path.Equals("list/equipment.lst", StringComparison.OrdinalIgnoreCase) || path.Equals("equipment/equipment.lst", StringComparison.OrdinalIgnoreCase) || path.Equals("equipment.lst", StringComparison.OrdinalIgnoreCase))) continue;
            var cells = Tokens(i);
            for (int at = 0; at + 1 < cells.Count; at++)
                if (cells[at].Value is int id && cells[at + 1].Value is string itemPath && itemPath.EndsWith(".equ", StringComparison.OrdinalIgnoreCase))
                {
                    itemPath = itemPath.Replace('\\', '/').Trim('/');
                    if (!itemPath.StartsWith("equipment/", StringComparison.OrdinalIgnoreCase)) itemPath = "equipment/" + itemPath;
                    registered[itemPath] = id;
                }
        }
        Console.Error.WriteLine($"avatar-crosswalk registered_equipment={registered.Count}");
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i).Replace('\\', '/');
            if (path.StartsWith("string/", StringComparison.OrdinalIgnoreCase) && path.EndsWith(".chn.str", StringComparison.OrdinalIgnoreCase))
                stringTables[path] = i;
            if (!path.StartsWith("equipment/character/", StringComparison.OrdinalIgnoreCase)
                || !path.EndsWith(".equ", StringComparison.OrdinalIgnoreCase)
                || !(path.Contains("/avatar/", StringComparison.OrdinalIgnoreCase) || path.Contains("/at_avatar/", StringComparison.OrdinalIgnoreCase))
                || archive.DataType(i) != 1) continue;
            equipmentScanned++;
            var tokens = Tokens(i);
            string job = Text(tokens, "animation job").Trim('[', ']').ToLowerInvariant();
            string slot = Text(tokens, "equipment type").Trim('[', ']').Replace(" avatar", "").ToLowerInvariant();
            int[] variation = Field(tokens, "variation").OfType<int>().Take(2).ToArray();
            if (job.Length == 0 || variation.Length != 2) continue;
            string key = $"{job}|{slot}|{variation[0]}|{variation[1]}";
            if (!registered.TryGetValue(path, out int id)) continue;
            allAppearanceKeys[id] = key;
            if (!wanted.Contains(key)) continue;
            ids.Add(id);
            avatars.Add(new() { ["key"] = key, ["id"] = id, ["path"] = path, ["name_key"] = Text(tokens, "name") });
            if (equipmentScanned % 10000 == 0) Console.Error.WriteLine($"avatar-crosswalk equipment={equipmentScanned} matched={avatars.Count}");
        }
        Console.Error.WriteLine($"avatar-crosswalk equipment_done={equipmentScanned} matched={avatars.Count}");
        var grantTags = new HashSet<string>(StringComparer.Ordinal) { "[package data]", "[cs display only]", "[avatar]", "[special avatar]", "[equipment]", "[equipment group]" };
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i).Replace('\\', '/');
            if (!path.StartsWith("stackable/", StringComparison.OrdinalIgnoreCase) || !path.EndsWith(".stk", StringComparison.OrdinalIgnoreCase) || archive.DataType(i) != 1) continue;
            stackableScanned++;
            var tokens = Tokens(i);
            string section = "";
            var references = new List<Dictionary<string, object?>>();
            for (int at = 0; at < tokens.Count; at++)
            {
                var cell = tokens[at];
                if (cell.Tag == 3 && cell.Value is string label) section = label;
                else if (cell.Value is int id && allAppearanceKeys.TryGetValue(id, out string? appearance) && grantTags.Contains(section))
                    references.Add(new() { ["id"] = id, ["key"] = appearance, ["section"] = section, ["cell"] = at });
            }
            if (references.Any(r => ids.Contains((int)r["id"]!)))
                packages.Add(new() { ["path"] = path, ["name_key"] = Text(tokens, "name"), ["type"] = Text(tokens, "stackable type"),
                    ["category_keys"] = Field(tokens, "booster category name").OfType<string>().ToArray(), ["references"] = references });
            if (stackableScanned % 20000 == 0) Console.Error.WriteLine($"avatar-crosswalk stackable={stackableScanned} matched_packages={packages.Count}");
        }
        void ResolveNames(List<Dictionary<string, object?>> rows, string table)
        {
            var keys = rows.Select(r => (string)r["name_key"]!).Concat(rows.SelectMany(r =>
                r.TryGetValue("category_keys", out object? v) && v is string[] array ? array : Array.Empty<string>())).ToHashSet(StringComparer.Ordinal);
            var values = new Dictionary<string, string>(StringComparer.Ordinal);
            if (stringTables.TryGetValue(table, out int tableIndex))
            {
                using var reader = new StreamReader(new MemoryStream(archive.ReadEntry(tableIndex), false), new UnicodeEncoding(false, false, true), true);
                while (reader.ReadLine() is { } line)
                {
                    int at = line.IndexOf('>');
                    if (at > 0 && keys.Contains(line[..at])) values[line[..at]] = line[(at + 1)..];
                }
            }
            foreach (var row in rows)
            {
                string key = (string)row["name_key"]!;
                row["name"] = values.GetValueOrDefault(key, key);
                if (row.TryGetValue("category_keys", out object? v) && v is string[] array)
                    row["categories"] = array.Select(k => values.GetValueOrDefault(k, k)).ToArray();
            }
        }
        ResolveNames(avatars, "string/equipment.chn.str");
        ResolveNames(packages, "string/stackable.chn.str");
        Directory.CreateDirectory(Path.GetDirectoryName(Path.GetFullPath(outputPath))!);
        File.WriteAllText(outputPath, JsonSerializer.Serialize(new { requested_keys = wanted.Count, equipment_scanned = equipmentScanned,
            stackable_scanned = stackableScanned, avatars, packages }), new UTF8Encoding(false));
        Console.WriteLine($"avatar-crosswalk keys={wanted.Count} avatars={avatars.Count} packages={packages.Count} output={outputPath}");
        return 0;
    }
}
