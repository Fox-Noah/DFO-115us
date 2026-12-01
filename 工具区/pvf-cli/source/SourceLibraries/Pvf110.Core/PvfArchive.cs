using System.Text;

namespace Pvf110.Core;

/// <summary>Shared read-only archive adapter used by the CLI and packaged server reader.</summary>
public sealed class PvfArchive : IDisposable
    {
        public required string FormatName { get; init; }
        public required int Count { get; init; }
        public required Func<int, string> FilePath { get; init; }
        public required Func<int, int> DataType { get; init; }
        public required Func<int, byte[]> ReadEntry { get; init; }
        /// <summary>条目名称池 magic（HASH 段 pairs 的 name 侧）。</summary>
        public required Func<int, int> NameMagic { get; init; }
        /// <summary>条目路径池 magic（HASH 段 pairs 的 path 侧，根目录为 0xFFFFFFFF）。</summary>
        public required Func<int, uint> PathMagic { get; init; }
        public required Pvf110Compiled Compiled { get; init; }
        public required Pvf110Reader? Pvf110 { get; init; }
        public required NkpiReader? Nkpi { get; init; }
        public ClassicPvfReader? Classic { get; init; }

        public void Dispose()
        {
            Classic?.Dispose();
            Nkpi?.Dispose();
        }
    
    public static PvfArchive OpenFile(string pvfPath, string? skdatPath = null, string? clientExePath = null, Encoding? textEncoding = null)
    {
        // Classic GUID headers are plain and unambiguous. Probe before Pvf110
        // so a classic archive never enters client key / sk.dat discovery.
        if (ClassicPvfReader.IsClassicFile(pvfPath))
        {
            var classic = ClassicPvfReader.OpenFile(pvfPath, textEncoding);
            return new PvfArchive
            {
                FormatName = "ClassicPvf",
                Count = classic.Entries.Count,
                FilePath = i => classic.Entries[i].Path,
                DataType = i => classic.DataType(classic.Entries[i]),
                ReadEntry = i => classic.ReadEntry(classic.Entries[i]),
                NameMagic = _ => throw new InvalidOperationException("classic PVF has string-table IDs, not name-pool magic offsets"),
                PathMagic = _ => throw new InvalidOperationException("classic PVF has file-tree paths, not name-pool magic offsets"),
                Compiled = new Pvf110Compiled(classic),
                Pvf110 = null,
                Nkpi = null,
                Classic = classic,
            };
        }

        // 1. NKPI / ProtectedNKPI（90CN）优先：无需 sk.dat；流式打开只读结构区，body 各组按需加载
        try
        {
            var r = NkpiReader.OpenFile(pvfPath);
            return new PvfArchive
            {
                FormatName = r.Format == NkpiFormatKind.Protected ? "ProtectedNKPI" : "StandardNKPI",
                Count = r.Entries.Count,
                FilePath = i => r.FilePath(r.Entries[i]),
                DataType = i => r.Entries[i].DataType,
                ReadEntry = i => r.ReadEntry(r.Entries[i]),
                NameMagic = i => r.Entries[i].NameOffset,
                PathMagic = i => r.Entries[i].PathOffset < 0 ? 0xFFFFFFFFu : unchecked((uint)r.Entries[i].PathOffset),
                Compiled = new Pvf110Compiled(r),
                Pvf110 = null,
                Nkpi = r,
            };
        }
        catch (InvalidDataException)
        {
            // NKPI 探测失败，继续按独立 Pvf110 归档处理
        }

        // 2. Pvf110（Builder 外层包装；sk.dat 三级回退：PVF_SKDAT → 同目录/上溯 → 内置 sk.dat）
        var p = Pvf110Reader.OpenPvf(pvfPath, skdatPath ?? Pvf110Support.FindSkDat(pvfPath), clientExePath);
        return new PvfArchive
        {
            FormatName = "Pvf110",
            Count = p.Entries.Count,
            FilePath = i => p.FilePath(p.Entries[i]),
            DataType = i => p.Entries[i].DataType,
            ReadEntry = i => p.ReadEntry(p.Entries[i]),
            NameMagic = i => p.Entries[i].NameOffset,
            PathMagic = i => p.Entries[i].PathOffset < 0 ? 0xFFFFFFFFu : unchecked((uint)p.Entries[i].PathOffset),
            Compiled = new Pvf110Compiled(p),
            Pvf110 = p,
            Nkpi = null,
        };
    }

}
