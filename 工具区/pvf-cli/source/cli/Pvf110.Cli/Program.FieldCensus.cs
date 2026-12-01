using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private sealed class CensusField
    {
        public long Occurrences { get; set; }
        public int Entries { get; set; }
        public SortedDictionary<string, long> TokenTags { get; } = new(StringComparer.Ordinal);
    }

    private sealed class CensusType
    {
        public int Entries { get; set; }
        public int CompiledEntries { get; set; }
        public int TextEntries { get; set; }
        public int BinaryAniEntries { get; set; }
        public int NonTextEntries { get; set; }
        public int FailedEntries { get; set; }
        public long Bytes { get; set; }
        public SortedDictionary<string, CensusField> Fields { get; } = new(StringComparer.Ordinal);
        public SortedDictionary<string, CensusField> BracketValues { get; } = new(StringComparer.Ordinal);
        public SortedDictionary<string, CensusField> TextLabelCandidates { get; } = new(StringComparer.Ordinal);
        public SortedDictionary<string, int> Failures { get; } = new(StringComparer.Ordinal);
    }

    // Aggregate only: entry bodies and complete file-path indexes are never emitted.
    private static int FieldCensus(string? output)
    {
        var archive = Open();
        var types = new SortedDictionary<string, CensusType>(StringComparer.Ordinal);
        var poolLabels = new SortedSet<string>(StringComparer.Ordinal);
        var encoding = TextEncoding ?? _defaultTextEncoding;
        int failed = 0;

        static bool Label(string text) => text.Length >= 3 && text[0] == '[' && text[^1] == ']'
            && !text.Any(char.IsControl)
            && text.AsSpan(1, text.Length - 2).IndexOfAny('[', ']') < 0;

        static void Add(SortedDictionary<string, CensusField> target, string text, string tag, HashSet<string> seen)
        {
            if (!target.TryGetValue(text, out var field)) target[text] = field = new();
            field.Occurrences++;
            if (seen.Add(text)) field.Entries++;
            field.TokenTags[tag] = field.TokenTags.GetValueOrDefault(tag) + 1;
        }

        for (int i = 0; i < archive.Count; i++)
        {
            string extension = Path.GetExtension(archive.FilePath(i)).TrimStart('.').ToLowerInvariant();
            if (extension.Length == 0) extension = "(none)";
            if (!types.TryGetValue(extension, out var type)) types[extension] = type = new();
            type.Entries++;
            try
            {
                byte[] data = archive.ReadEntry(i);
                type.Bytes += data.Length;
                var seenFields = new HashSet<string>(StringComparer.Ordinal);
                var seenValues = new HashSet<string>(StringComparer.Ordinal);
                if (archive.DataType(i) == 1)
                {
                    type.CompiledEntries++;
                    foreach (var (tag, value, _) in archive.Compiled.DecodeTokens(data))
                    {
                        if (tag == 0xFF) throw new InvalidDataException("trailing incomplete compiled cell");
                        if (value is not string text || !Label(text)) continue;
                        if (tag == Pvf110Compiled.TagS03)
                            Add(type.Fields, text, $"0x{tag:X2}", seenFields);
                        else if (tag is Pvf110Compiled.TagS06 or Pvf110Compiled.TagS08 or 0x05 or 0x07 or 0x09)
                            Add(type.BracketValues, text, $"0x{tag:X2}", seenValues);
                    }
                }
                else if (archive.Classic != null && extension == "ani")
                {
                    var ani = ClassicBinaryAni.Decode(data);
                    type.BinaryAniEntries++;
                    foreach (var cell in ani.Cells)
                        if (cell.Type == 3 && cell.Text is string text && Label(text))
                            Add(type.Fields, text, "classic-binary-ani", seenFields);
                }
                else
                {
                    string text = encoding.GetString(data);
                    if (!encoding.GetBytes(text).AsSpan().SequenceEqual(data) || text.TrimEnd('\0').Contains('\0'))
                    {
                        type.NonTextEntries++;
                        continue;
                    }
                    type.TextEntries++;
                    using var reader = new StringReader(text.TrimEnd('\0'));
                    while (reader.ReadLine() is string line)
                    {
                        string candidate = line.Trim();
                        if (Label(candidate)) Add(type.TextLabelCandidates, candidate, "text-line", seenFields);
                    }
                }
            }
            catch (Exception ex) when (ex is InvalidDataException or ArgumentException or IndexOutOfRangeException)
            {
                failed++;
                type.FailedEntries++;
                string reason = ex.GetType().Name + ": " + ex.Message;
                type.Failures[reason] = type.Failures.GetValueOrDefault(reason) + 1;
            }
            if ((i + 1) % 25000 == 0) Console.Error.WriteLine($"field-census entries={i + 1}/{archive.Count}");
        }

        if (archive.Classic is { } classic)
        {
            for (int i = 0; i < classic.StringCount; i++)
            {
                string text = classic.ResolveString(i);
                if (Label(text)) poolLabels.Add(text);
            }
        }
        else
        {
            byte[] utf8 = archive.Nkpi?.Utf8Pool ?? archive.Pvf110!.Utf8Pool;
            byte[] utf16 = archive.Nkpi?.Utf16Pool ?? archive.Pvf110!.Utf16Pool;
            foreach (string text in Encoding.UTF8.GetString(utf8).Split('\0'))
                if (Label(text)) poolLabels.Add(text);
            foreach (string text in Encoding.Unicode.GetString(utf16).Split('\0'))
                if (Label(text)) poolLabels.Add(text);
        }
        var result = new
        {
            schema = "pvf-field-census-v1",
            source = PvfPath,
            format = archive.FormatName,
            entries = archive.Count,
            failedEntries = failed,
            fieldRule = "Decoded semantic token TagS03 with complete [label]; closing labels retained separately by exact spelling. Bracket values and text-line candidates are not declared fields.",
            textEncoding = encoding.WebName,
            fullExport = false,
            pathIndexEmitted = false,
            poolLabels,
            types
        };
        string json = JsonSerializer.Serialize(result, new JsonSerializerOptions { WriteIndented = true });
        if (output == null) Console.WriteLine(json);
        else
        {
            string path = Path.GetFullPath(output);
            Directory.CreateDirectory(Path.GetDirectoryName(path)!);
            File.WriteAllText(path, json, new UTF8Encoding(false));
            Console.WriteLine($"field-census output={path} entries={archive.Count} typeClasses={types.Count} fieldPairs={types.Sum(t => t.Value.Fields.Count)} failedEntries={failed}");
        }
        return failed == 0 ? 0 : 2;
    }
}
