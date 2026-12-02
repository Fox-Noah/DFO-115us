using System.Security.Cryptography;
using System.Text;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private static int EquipmentAttachRewrite(string[] args)
    {
        if (args.Length != 4 || args[3] is not ("--check" or "--write"))
            throw new ArgumentException("equipment-attach-rewrite <expected-source-sha256> <temporary-directory> --check|--write");
        bool write = args[3] == "--write";
        using var sourceStream = File.OpenRead(PvfPath);
        string sourceHash = Convert.ToHexString(SHA256.HashData(sourceStream));
        if (!sourceHash.Equals(args[1], StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("Equipment rewrite source hash mismatch");
        Archive archive = RequirePvf110(Open());
        var reader = archive.Pvf110!;
        var (paths, _) = EquipmentAttachIndex(archive);
        var pool = Pvf110NamePool.FromReader(reader);
        if (!pool.TryGetMagic("[attach type]", out int attachRef) ||
            !pool.TryGetMagic("[free]", out int freeRef))
            throw new InvalidDataException("Required existing name-table strings missing");

        string directory = Path.GetFullPath(args[2]);
        string candidate = Path.Combine(directory, "Script.pvf");
        string skPath = Path.Combine(directory, "sk.dat");
        string reportPath = Path.Combine(directory, "equipment-attach-before.tsv");
        if (Path.GetDirectoryName(Path.GetFullPath(PvfPath))!.Equals(directory, StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("Output must be outside the live PVF directory");
        Directory.CreateDirectory(directory);
        var edits = new Dictionary<int, byte[]>();
        int unchanged = 0, inserted = 0, replaced = 0;
        using (var report = new StreamWriter(new FileStream(reportPath, FileMode.CreateNew), new UTF8Encoding(false)))
        {
            report.WriteLine("path\tcell_index\tbefore_hex\tafter_hex");
            foreach (var entry in reader.Entries)
            {
                string path = archive.FilePath(entry.Index);
                if (!Path.GetExtension(path).Equals(".equ", StringComparison.OrdinalIgnoreCase) ||
                    !paths.Remove(NormalizeArchivePath(path)))
                    continue;
                if (entry.DataType != 1)
                    throw new InvalidDataException($"Equipment is not a compiled script: {path}");
                byte[] data = reader.ReadEntry(entry);
                if (data.Length % 5 != 0)
                    throw new InvalidDataException($"Invalid compiled equipment length: {path}");
                bool hasAttach = false, changed = false;
                for (int offset = 0; offset < data.Length; offset += 5)
                {
                    if (data[offset] != Pvf110Compiled.TagS03 ||
                        archive.Compiled.Resolve(BitConverter.ToInt32(data, offset + 1)) != "[attach type]")
                        continue;
                    hasAttach = true;
                    if (offset + 10 > data.Length || data[offset + 5] != Pvf110Compiled.TagS06)
                        throw new InvalidDataException($"Invalid equipment binding at {path}:{offset / 5}");
                    int value = BitConverter.ToInt32(data, offset + 6);
                    if (archive.Compiled.Resolve(value) == "[free]") continue;
                    string before = Convert.ToHexString(data.AsSpan(offset + 5, 5));
                    BitConverter.TryWriteBytes(data.AsSpan(offset + 6, 4), freeRef);
                    report.WriteLine($"{path}\t{offset / 5 + 1}\t{before}\t{Convert.ToHexString(data.AsSpan(offset + 5, 5))}");
                    changed = true;
                }
                if (!hasAttach)
                {
                    int end = data.Length;
                    Array.Resize(ref data, end + 10);
                    data[end] = Pvf110Compiled.TagS03;
                    data[end + 5] = Pvf110Compiled.TagS06;
                    BitConverter.TryWriteBytes(data.AsSpan(end + 1, 4), attachRef);
                    BitConverter.TryWriteBytes(data.AsSpan(end + 6, 4), freeRef);
                    report.WriteLine($"{path}\t{end / 5}\t\t{Convert.ToHexString(data.AsSpan(end, 10))}");
                    changed = true;
                    inserted++;
                }
                else if (changed) replaced++;
                else unchanged++;
                if (write && changed) edits.Add(entry.Index, data);
            }
        }
        if (paths.Count != 0)
            throw new InvalidDataException($"Equipment index contains {paths.Count} missing scripts");
        Console.WriteLine($"equipment-attach: unchanged={unchanged} replaced={replaced} inserted={inserted} report={reportPath}");
        if (!write || edits.Count == 0) return 0;

        bool madePvf = false, madeSk = false;
        try
        {
            byte[] sk;
            using (var output = new FileStream(candidate, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None))
            {
                madePvf = true;
                (_, sk) = Pvf110Rebuilder.RebuildToStream(reader, output,
                    e => edits.TryGetValue(e.Index, out byte[]? data) ? data : reader.ReadEntry(e),
                    new BatchProgressReporter(), e => edits.ContainsKey(e.Index));
            }
            using (var output = new FileStream(skPath, FileMode.CreateNew))
            {
                madeSk = true;
                output.Write(sk);
            }
            VerifyCellPatchArchive(reader, Pvf110Reader.OpenPvf(candidate, skPath, ClientExePath), edits);
            Console.WriteLine($"equipment-attach verified: {candidate}, sk_unchanged={sk.AsSpan().SequenceEqual(reader.SkDatBytes)}");
            return 0;
        }
        catch
        {
            if (madePvf) File.Delete(candidate);
            if (madeSk) File.Delete(skPath);
            throw;
        }
    }
}
