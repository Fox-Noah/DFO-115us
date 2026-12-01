// 脚本源增量同步的持久索引（.pvf-sync/scan-index.bin）。
// 不存文件态快照——未变的文件不产生任何工作。存三类东西：
//   1. 目录 FRN→父链 表（journal 记录里的 frn 翻译成 relpath 的唯一依据）；
//   2. 清单 relpath→行偏移 哈希表（免解析 1GB manifest.tsv 的按需查找）；
//   3. 孤儿清单（manifest 有记录但文件缺失）与 added-pending（文件有而清单无）。
// 任一校验不过（journalId/水位/manifest 指纹/目录身份）→ 调用方退回全量扫描。
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace Pvf110.Cli;

internal sealed class ScriptSourceIndex
{
    internal const int Version = 1;
    private const ulong Magic = 0x3130584449535650; // "PVSIDX01" LE
    internal const string IndexFileName = "scan-index.bin";

    // ── 头部状态 ──
    internal ulong JournalId;
    internal long LastUsn;
    internal long ManifestSize;
    internal long ManifestMtimeTicks;
    internal long FileCount;
    internal ulong RootFrn;
    internal string ScriptDir = "";

    internal sealed class DirNode
    {
        public ulong ParentFrn;
        public string Name = "";
        public bool Gone;   // 本窗口内已删除的目录，保留到窗口结束供子文件解析
    }

    internal sealed class Orphan
    {
        public string RelPath = "";
        public long Size;
        public long MtimeTicks;
        public string Sha256 = "";
    }

    internal Dictionary<ulong, DirNode> Dirs = new();
    internal (ulong hash, ulong off)[] ManifestHash = Array.Empty<(ulong, ulong)>();
    internal Dictionary<string, Orphan> Orphans = new(StringComparer.OrdinalIgnoreCase);
    internal HashSet<string> AddedPending = new(StringComparer.OrdinalIgnoreCase);

    // ── 序列化 ──

    internal static ScriptSourceIndex? Load(string path)
    {
        try
        {
            using var fs = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read, 1 << 20);
            using var br = new BinaryReader(fs, Encoding.UTF8);
            if (br.ReadUInt64() != Magic || br.ReadUInt32() != Version) return null;
            var ix = new ScriptSourceIndex
            {
                JournalId = br.ReadUInt64(),
                LastUsn = br.ReadInt64(),
                ManifestSize = br.ReadInt64(),
                ManifestMtimeTicks = br.ReadInt64(),
                FileCount = br.ReadInt64(),
                RootFrn = br.ReadUInt64(),
            };
            int dirLen = br.ReadUInt16();
            ix.ScriptDir = Encoding.UTF8.GetString(br.ReadBytes(dirLen));

            int dirCount = br.ReadInt32();
            for (int i = 0; i < dirCount; i++)
            {
                ulong frn = br.ReadUInt64();
                var node = new DirNode { ParentFrn = br.ReadUInt64(), Gone = br.ReadByte() != 0 };
                int nameLen = br.ReadUInt16();
                node.Name = Encoding.Unicode.GetString(br.ReadBytes(nameLen));
                ix.Dirs[frn] = node;
            }

            int hashCount = br.ReadInt32();
            ix.ManifestHash = new (ulong, ulong)[hashCount];
            for (int i = 0; i < hashCount; i++)
                ix.ManifestHash[i] = (br.ReadUInt64(), br.ReadUInt64());

            int orphanCount = br.ReadInt32();
            for (int i = 0; i < orphanCount; i++)
            {
                int relLen = br.ReadUInt16();
                var o = new Orphan
                {
                    RelPath = Encoding.UTF8.GetString(br.ReadBytes(relLen)),
                    Size = br.ReadInt64(),
                    MtimeTicks = br.ReadInt64(),
                };
                int shaLen = br.ReadByte();
                o.Sha256 = Encoding.ASCII.GetString(br.ReadBytes(shaLen));
                ix.Orphans[o.RelPath] = o;
            }

            int addedCount = br.ReadInt32();
            for (int i = 0; i < addedCount; i++)
            {
                int relLen = br.ReadUInt16();
                ix.AddedPending.Add(Encoding.UTF8.GetString(br.ReadBytes(relLen)));
            }
            return ix;
        }
        catch { return null; }
    }

    internal void Save(string path)
    {
        string tmp = path + ".tmp";
        using (var fs = new FileStream(tmp, FileMode.Create, FileAccess.Write, FileShare.None, 1 << 20))
        using (var w = new BinaryWriter(fs, Encoding.UTF8))
        {
            w.Write(Magic);
            w.Write(Version);
            w.Write(JournalId);
            w.Write(LastUsn);
            w.Write(ManifestSize);
            w.Write(ManifestMtimeTicks);
            w.Write(FileCount);
            w.Write(RootFrn);
            byte[] dirBytes = Encoding.UTF8.GetBytes(ScriptDir);
            w.Write((ushort)dirBytes.Length);
            w.Write(dirBytes);

            w.Write(Dirs.Count);
            foreach (var kv in Dirs)
            {
                w.Write(kv.Key);
                w.Write(kv.Value.ParentFrn);
                w.Write((byte)(kv.Value.Gone ? 1 : 0));
                byte[] name = Encoding.Unicode.GetBytes(kv.Value.Name);
                w.Write((ushort)name.Length);
                w.Write(name);
            }

            w.Write(ManifestHash.Length);
            foreach (var (h, off) in ManifestHash) { w.Write(h); w.Write(off); }

            w.Write(Orphans.Count);
            foreach (var o in Orphans.Values)
            {
                byte[] rel = Encoding.UTF8.GetBytes(o.RelPath);
                w.Write((ushort)rel.Length);
                w.Write(rel);
                w.Write(o.Size);
                w.Write(o.MtimeTicks);
                byte[] sha = Encoding.ASCII.GetBytes(o.Sha256);
                w.Write((byte)sha.Length);
                w.Write(sha);
            }

            w.Write(AddedPending.Count);
            foreach (var rel in AddedPending)
            {
                byte[] b = Encoding.UTF8.GetBytes(rel);
                w.Write((ushort)b.Length);
                w.Write(b);
            }
            w.Flush();
        }
        if (File.Exists(path)) File.Replace(tmp, path, null, ignoreMetadataErrors: true);
        else File.Move(tmp, path);
    }

    /// <summary>noop 运行只改水位与计数时，就地覆写头部固定字段，不重写整文件。</summary>
    internal void UpdateHeaderInPlace(string path)
    {
        using var fs = new FileStream(path, FileMode.Open, FileAccess.Write, FileShare.None, 1 << 16);
        fs.Position = 8 + 4; // magic + version
        using var w = new BinaryWriter(fs, Encoding.UTF8, leaveOpen: true);
        w.Write(JournalId);
        w.Write(LastUsn);
        w.Write(ManifestSize);
        w.Write(ManifestMtimeTicks);
        w.Write(FileCount);
    }

    // ── 目录 FRN 解析 ──

    /// <summary>目录 FRN → 完整路径；不在脚本树内（或链断）返回 null。</summary>
    internal string? DirPathOf(ulong frn)
    {
        var names = new List<string>(8);
        ulong cur = frn;
        for (int depth = 0; depth < 4096; depth++)
        {
            if (cur == RootFrn)
            {
                var sb = new StringBuilder(ScriptDir);
                for (int i = names.Count - 1; i >= 0; i--)
                {
                    sb.Append('\\').Append(names[i]);
                }
                return sb.ToString();
            }
            if (!Dirs.TryGetValue(cur, out var node)) return null;
            if (node.ParentFrn == 0) return null;
            names.Add(node.Name);
            cur = node.ParentFrn;
        }
        return null;
    }

    // ── 清单哈希查找（relpath → 行） ──

    internal static ulong HashRel(string rel)
    {
        byte[] bytes = Encoding.UTF8.GetBytes(rel.ToUpperInvariant());
        return BitConverter.ToUInt64(SHA256.HashData(bytes), 0);
    }

    /// <summary>流式单遍扫清单，产出按 hash 排序的 (relpathHash, 行字节偏移) 表。
    /// 行首字段在过行时直接收进小缓冲，不回读。</summary>
    internal static (ulong hash, ulong off)[] BuildManifestHash(string manifestPath)
    {
        var list = new List<(ulong, ulong)>(1 << 22);
        var fieldBuf = new byte[4096];
        using var fs = new FileStream(manifestPath, FileMode.Open, FileAccess.Read, FileShare.Read, 1 << 20);
        using var sha = SHA256.Create();
        var buf = new byte[1 << 20];
        long streamPos = 0;
        long lineStart = 0;
        int fieldLen = 0;
        bool fieldDone = false;
        bool skipLine = false;
        void Commit()
        {
            if (!skipLine && fieldLen > 0 && fieldBuf[0] != (byte)'#')
            {
                ulong h = BitConverter.ToUInt64(
                    sha.ComputeHash(UpperUtf8(fieldBuf, fieldLen)), 0);
                list.Add((h, (ulong)lineStart));
            }
            fieldLen = 0;
            fieldDone = false;
            skipLine = false;
        }
        int n;
        while ((n = fs.Read(buf, 0, buf.Length)) > 0)
        {
            for (int i = 0; i < n; i++)
            {
                byte b = buf[i];
                long cur = streamPos + i;
                if (b == (byte)'\n')
                {
                    Commit();
                    lineStart = cur + 1;
                    continue;
                }
                if (fieldDone || skipLine) continue;
                if (b == (byte)'\t') { fieldDone = true; continue; }
                if (fieldLen < fieldBuf.Length) fieldBuf[fieldLen++] = b;
                else skipLine = true;
            }
            streamPos += n;
        }
        if (lineStart < streamPos) Commit();
        list.Sort((a, b) => a.Item1 != b.Item1 ? a.Item1.CompareTo(b.Item1) : a.Item2.CompareTo(b.Item2));
        return list.ToArray();
    }

    private static byte[] UpperUtf8(byte[] raw, int len)
    {
        string s = Encoding.UTF8.GetString(raw, 0, len);
        return Encoding.UTF8.GetBytes(s.ToUpperInvariant());
    }

    /// <summary>按行偏移读取清单行文本（UTF-8）。</summary>
    internal static string ReadManifestLine(FileStream manifest, ulong off)
    {
        manifest.Position = (long)off;
        var buf = new byte[8192];
        var sb = new StringBuilder();
        while (true)
        {
            int n = manifest.Read(buf, 0, buf.Length);
            if (n <= 0) break;
            int nl = Array.IndexOf(buf, (byte)'\n', 0, n);
            if (nl >= 0)
            {
                sb.Append(Encoding.UTF8.GetString(buf, 0, nl));
                break;
            }
            sb.Append(Encoding.UTF8.GetString(buf, 0, n));
        }
        return sb.ToString().TrimEnd('\r');
    }

    /// <summary>在哈希表里查 relpath 的清单行；命中返回行文本与偏移。</summary>
    internal bool TryManifestLine(FileStream manifest, string rel, out string? line, out ulong lineOff)
    {
        line = null;
        lineOff = 0;
        ulong h = HashRel(rel);
        var arr = ManifestHash;
        int lo = 0, hi = arr.Length - 1, found = -1;
        while (lo <= hi)
        {
            int mid = (lo + hi) >> 1;
            int cmp = arr[mid].hash.CompareTo(h);
            if (cmp == 0) { found = mid; break; }
            if (cmp < 0) lo = mid + 1; else hi = mid - 1;
        }
        if (found < 0) return false;
        int first = found;
        while (first > 0 && arr[first - 1].hash == h) first--;
        int last = found;
        while (last + 1 < arr.Length && arr[last + 1].hash == h) last++;
        for (int i = first; i <= last; i++)
        {
            string text = ReadManifestLine(manifest, arr[i].off);
            int tab = text.IndexOf('\t');
            string relField = tab >= 0 ? text[..tab] : text;
            if (string.Equals(relField, rel, StringComparison.OrdinalIgnoreCase))
            {
                line = text;
                lineOff = arr[i].off;
                return true;
            }
        }
        return false;
    }

    /// <summary>解析清单行为 (size, mtimeTicks, sha256, dataType)。</summary>
    internal static (long size, long mtime, string sha, int dataType) ParseManifestEntry(string line)
    {
        string[] parts = line.Split('\t');
        long size = parts.Length > 2 && long.TryParse(parts[2], out long s) ? s : -1;
        long mt = parts.Length > 3 && long.TryParse(parts[3], out long m) ? m : -1;
        int dt = parts.Length > 1 && int.TryParse(parts[1], out int d) ? d : 1;
        string sha = parts.Length > 4 ? parts[4] : "";
        return (size, mt, sha, dt);
    }

    // ── 目录 FRN 获取（索引构建时逐目录取得；代价只在全量基线一次） ──

    internal static bool TryFileId(string path, out ulong frn)
    {
        frn = 0;
        try
        {
            using var h = File.OpenHandle(path, FileMode.Open, FileAccess.Read, FileShare.ReadWrite | FileShare.Delete,
                (FileOptions)0x02000000 /*FILE_FLAG_BACKUP_SEMANTICS*/);
            var info = new FILE_ID_INFO();
            if (!GetFileInformationByHandleEx(h, 18 /*FileIdInfo*/, ref info, Marshal.SizeOf<FILE_ID_INFO>()))
                return false;
            frn = (ulong)info.FileId.LowPart;
            return true;
        }
        catch { return false; }
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct FILE_ID_128_PHYS
    {
        public long LowPart;
        public long HighPart;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct FILE_ID_INFO
    {
        public ulong VolumeSerialNumber;
        public FILE_ID_128_PHYS FileId;
    }

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool GetFileInformationByHandleEx(SafeFileHandle h, int infoClass,
        ref FILE_ID_INFO info, int size);
}
