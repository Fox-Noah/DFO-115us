using System.Security.Cryptography;
using System.Text.Json.Serialization;
using Pvf110.Core;

namespace Pvf110.Cli;

internal sealed class CellPatchManifest
{
    [JsonPropertyName("schema")] public string Schema { get; set; } = "";
    [JsonPropertyName("entries")] public List<CellPatchEntry> Entries { get; set; } = new();
}

internal sealed class CellPatchEntry
{
    [JsonPropertyName("path")] public string Path { get; set; } = "";
    [JsonPropertyName("expected_sha256")] public string ExpectedSha256 { get; set; } = "";
    [JsonPropertyName("changes")] public List<CellPatchChange> Changes { get; set; } = new();
}

internal sealed class CellPatchChange
{
    [JsonPropertyName("cell_index")] public int CellIndex { get; set; }
    [JsonPropertyName("expected_hex")] public string ExpectedHex { get; set; } = "";
    [JsonPropertyName("replacement_hex")] public string ReplacementHex { get; set; } = "";
}

/// <summary>Guarded numeric cell changes; numeric type conversion requires explicit opt-in.</summary>
internal static class GuardedCellPatch
{
    internal static byte[] Apply(byte[] source, CellPatchEntry plan, bool allowNativeFloat = false, bool allowTypeConversion = false)
    {
        if (source.Length % 5 != 0)
            throw new InvalidDataException($"{plan.Path}: type-1 entry is not cell-aligned");
        if (plan.ExpectedSha256 is null || plan.ExpectedSha256.Length != 64 ||
            !Convert.ToHexString(SHA256.HashData(source)).Equals(plan.ExpectedSha256, StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException($"{plan.Path}: current entry SHA-256 does not match the reviewed baseline");
        if (plan.Changes is null || plan.Changes.Count == 0)
            throw new InvalidDataException($"{plan.Path}: no cell changes");

        var indices = new HashSet<int>();
        var replacements = new List<(int Offset, byte[] Bytes)>();
        foreach (CellPatchChange change in plan.Changes)
        {
            if (change is null || change.CellIndex < 0 || change.CellIndex >= source.Length / 5)
                throw new InvalidDataException($"{plan.Path}: cell index outside current entry");
            if (!indices.Add(change.CellIndex))
                throw new InvalidDataException($"{plan.Path}: duplicate cell index {change.CellIndex}");
            byte[] before = ParseCell(change.ExpectedHex, plan.Path);
            byte[] after = ParseCell(change.ReplacementHex, plan.Path);
            bool beforeNumeric = before[0] == Pvf110Compiled.TagI32 || (allowNativeFloat && before[0] == Pvf110Compiled.TagF32);
            bool afterNumeric = after[0] == Pvf110Compiled.TagI32 || (allowNativeFloat && after[0] == Pvf110Compiled.TagF32);
            if (!beforeNumeric || !afterNumeric || (before[0] != after[0] && !allowTypeConversion))
                throw new InvalidDataException($"{plan.Path}: cell {change.CellIndex} requires allowed numeric types; conversion requires explicit opt-in");
            if ((before[0] == Pvf110Compiled.TagF32 && !float.IsFinite(BitConverter.ToSingle(before, 1))) ||
                (after[0] == Pvf110Compiled.TagF32 && !float.IsFinite(BitConverter.ToSingle(after, 1))))
                throw new InvalidDataException($"{plan.Path}: cell {change.CellIndex} F32 must be finite");
            int offset = change.CellIndex * 5;
            if (!source.AsSpan(offset, 5).SequenceEqual(before))
                throw new InvalidDataException($"{plan.Path}: cell {change.CellIndex} current bytes differ from expected_hex");
            replacements.Add((offset, after));
        }

        // Preflight every guard before changing anything, then preserve the other bytes.
        byte[] result = (byte[])source.Clone();
        foreach ((int offset, byte[] bytes) in replacements)
            bytes.CopyTo(result, offset);
        return result;
    }

    private static byte[] ParseCell(string? hex, string path)
    {
        if (hex is null || hex.Length != 10)
            throw new InvalidDataException($"{path}: each cell must be exactly five bytes as ten hex digits");
        try { return Convert.FromHexString(hex); }
        catch (FormatException error) { throw new InvalidDataException($"{path}: malformed cell hex", error); }
    }
}
