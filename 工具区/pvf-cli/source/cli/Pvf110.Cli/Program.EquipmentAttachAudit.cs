using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    // Read only: report EQU field coverage and representative paths, without
    // exporting equipment records or opening a writable archive.
    private static int EquipmentAttachAudit()
    {
        Archive archive = RequirePvf110(Open());
        var (indexed, indexRows) = EquipmentAttachIndex(archive);
        var unresolved = new HashSet<string>(indexed, indexed.Comparer);
        var counts = new Dictionary<string, int>(StringComparer.Ordinal);
        var examples = new Dictionary<string, List<string>>(StringComparer.Ordinal);
        var indexedCounts = new Dictionary<string, int>(StringComparer.Ordinal);
        var kinds = new Dictionary<string, int>(StringComparer.Ordinal);
        for (int index = 0; index < archive.Count; index++)
        {
            string path = archive.FilePath(index);
            if (!Path.GetExtension(path).Equals(".equ", StringComparison.OrdinalIgnoreCase))
                continue;

            string category;
            if (archive.DataType(index) != 1)
            {
                category = "non-script";
            }
            else
            {
                var cells = archive.Compiled.DecodeTokens(archive.ReadEntry(index));
                var fields = new List<string>();
                bool inherits = false;
                for (int i = 0; i < cells.Count; i++)
                {
                    if (cells[i].tag != Pvf110Compiled.TagS03)
                        continue;
                    string label = (string)cells[i].value;
                    if (label == "[import script]")
                        inherits = true;
                    if (label is not ("[equipment type]" or "[attach type]"))
                        continue;

                    string value = i + 1 < cells.Count && cells[i + 1].tag == Pvf110Compiled.TagS06
                        ? (string)cells[i + 1].value
                        : "invalid-value";
                    if (label == "[equipment type]")
                        kinds[value] = kinds.GetValueOrDefault(value) + 1;
                    else
                        fields.Add(value);
                }
                category = fields.Count switch
                {
                    0 => inherits ? "inherited" : "missing",
                    1 => fields[0],
                    _ => "multiple"
                };
            }
            if (unresolved.Remove(NormalizeArchivePath(path)))
                indexedCounts[category] = indexedCounts.GetValueOrDefault(category) + 1;
            counts[category] = counts.GetValueOrDefault(category) + 1;
            if (!examples.TryGetValue(category, out var paths))
                examples[category] = paths = new List<string>();
            if (paths.Count < 5)
                paths.Add(path);
        }
        Console.WriteLine(JsonSerializer.Serialize(new {
            total = counts.Values.Sum(), counts, kinds, examples,
            indexRows, indexPaths = indexed.Count, indexedCounts,
            unresolved = unresolved.Count, unresolvedExamples = unresolved.Order().Take(12)
        }));
        return 0;
    }

    private static (HashSet<string> Paths, int Rows) EquipmentAttachIndex(Archive archive)
    {
        var reader = archive.Pvf110!;
        var equipmentIndex = reader.Entries.First(e =>
            archive.FilePath(e.Index).Equals("list/equipment.lst", StringComparison.OrdinalIgnoreCase));
        var indexCells = archive.Compiled.DecodeTokens(reader.ReadEntry(equipmentIndex));
        var indexed = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < indexCells.Count; i += 2)
        {
            if (i + 1 >= indexCells.Count || indexCells[i].tag != Pvf110Compiled.TagI32 ||
                indexCells[i + 1].tag != Pvf110Compiled.TagS06)
                throw new InvalidDataException($"Invalid equipment index at cell {i}");
            string path = NormalizeArchivePath((string)indexCells[i + 1].value);
            if (Path.GetExtension(path).Equals(".equ", StringComparison.OrdinalIgnoreCase))
                indexed.Add(path);
        }
        return (indexed, indexCells.Count / 2);
    }
}
