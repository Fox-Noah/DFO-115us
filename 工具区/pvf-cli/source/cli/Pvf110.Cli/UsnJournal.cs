// USN 变更日志读取：增量同步的真实变更来源。
// NTFS 日志记录卷上每一次文件改动；从上次水位读增量即可避免全量枚举
// 565 万条脚本源。日志不可用/回卷/越权时返回 null/false，由调用方退回全量扫描。
using System.Runtime.InteropServices;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace Pvf110.Cli;

internal static class UsnJournal
{
    // 只关心会影响「文件是否还在、内容/属性是否变过」的原因位。
    internal const uint ReasonMaskRelevant =
        0x00000001u | // DATA_OVERWRITE
        0x00000002u | // DATA_EXTEND
        0x00000004u | // DATA_TRUNCATION
        0x00000010u | // NAMED_DATA_OVERWRITE
        0x00000020u | // NAMED_DATA_EXTEND
        0x00000040u | // NAMED_DATA_TRUNCATION
        0x00000100u | // FILE_CREATE
        0x00000200u | // FILE_DELETE
        0x00001000u | // RENAME_OLD_NAME
        0x00002000u | // RENAME_NEW_NAME
        0x00008000u | // BASIC_INFO_CHANGE
        0x00010000u | // HARD_LINK_CHANGE
        0x00020000u | // COMPRESSION_CHANGE
        0x00040000u | // ENCRYPTION_CHANGE
        0x00080000u | // OBJECT_ID_CHANGE
        0x00100000u | // REPARSE_POINT_CHANGE
        0x00200000u | // STREAM_CHANGE
        0x80000000u;  // CLOSE

    internal const uint ReasonDelete = 0x00000200u;
    internal const uint ReasonRenameOld = 0x00001000u;
    internal const uint ReasonRenameNew = 0x00002000u;
    internal const uint ReasonCreate = 0x00000100u;
    internal const uint AttrDirectory = 0x00000010u;

    internal sealed class JournalInfo
    {
        public ulong JournalId;
        public long FirstUsn;
        public long NextUsn;
        public long LowestValidUsn;
        public long MaxUsn;
        public long MaximumSize;
    }

    /// <summary>一条 USN 记录里同步关心的部分。</summary>
    internal struct UsnChange
    {
        public ulong Frn;
        public ulong ParentFrn;
        public long Usn;
        public uint Reason;
        public uint Attributes;
        public string Name;
        public bool IsDirectory => (Attributes & AttrDirectory) != 0;
    }

    // FSCTL 数值必须与 winioctl.h 的 CTL_CODE 结果逐位一致：
    //   FSCTL_QUERY_USN_JOURNAL  = 0x000900F4（function 61 / METHOD_BUFFERED）
    //   FSCTL_READ_USN_JOURNAL   = 0x000900BB（function 46 / METHOD_NEITHER）
    // 2026-10-17：此处曾把 QUERY 写成 0x000900E8（不是任何已文档化的 FSCTL），
    // 导致 QueryJournal 恒失败、增量路径每次都静默退回全量扫描。
    private const uint FsctlQueryUsnJournal = 0x000900f4;
    private const uint FsctlReadUsnJournal = 0x000900bb;
    private const uint GenericRead = 0x80000000;
    private const uint FileShareAll = 0x00000007;

    /// <summary>打开卷句柄（需要管理员）。失败返回 null。</summary>
    internal static SafeFileHandle? OpenVolume(string volumeRoot)
    {
        // volumeRoot 形如 "D:\" 或 "D:"。
        string path = "\\\\.\\" + volumeRoot.TrimEnd('\\');
        var h = CreateFileW(path, GenericRead, FileShareAll, IntPtr.Zero,
            3 /*OPEN_EXISTING*/, 0x02000000 /*FILE_FLAG_BACKUP_SEMANTICS*/, IntPtr.Zero);
        return h.IsInvalid ? null : h;
    }

    internal static string? VolumeRootOf(string dir)
    {
        string? root = Path.GetPathRoot(dir);
        return string.IsNullOrEmpty(root) ? null : root;
    }

    internal static JournalInfo? QueryJournal(SafeFileHandle volume)
    {
        int size = Marshal.SizeOf<USN_JOURNAL_DATA_V2>();
        IntPtr buf = Marshal.AllocHGlobal(size);
        try
        {
            if (!DeviceIoControl(volume, FsctlQueryUsnJournal, IntPtr.Zero, 0,
                    buf, size, out _, IntPtr.Zero))
                return null;
            var d = Marshal.PtrToStructure<USN_JOURNAL_DATA_V2>(buf);
            return new JournalInfo
            {
                JournalId = d.UsnJournalID,
                FirstUsn = d.FirstUsn,
                NextUsn = d.NextUsn,
                LowestValidUsn = d.LowestValidUsn,
                MaxUsn = d.MaxUsn,
                MaximumSize = d.MaximumSize,
            };
        }
        finally { Marshal.FreeHGlobal(buf); }
    }

    /// <summary>从 startUsn 起读增量记录，读到 <paramref name="stopAtUsn"/> 即停。
    ///
    /// 上界必须由调用方给（读之前用 QueryJournal 取一次 NextUsn）。不设上界时日志
    /// 尾部会随着任何进程的写入一直往前走，循环永远追不上——2026-10-17 实测一次
    /// 提权全量扫描跑 46 分钟仍未退出，CPU 满载、内存 4 GB，就是这里在空转。
    /// 水位停在 stopAtUsn，之后的新记录留给下一次增量，语义完全不丢。
    ///
    /// 失败时 <paramref name="error"/> 带上 Win32 错误码与实际读到的字节数：
    /// 只报「read-journal」无法排查——2026-10-18 启动器就因此静默退回全量 3 分钟。
    ///
    /// 返回 false 有两种含义：读取本身失败，或回调主动要求停止（error=classifier-need-full），
    /// 由调用方按需区分。</summary>
    internal static bool ReadChanges(SafeFileHandle volume, ulong journalId, long startUsn,
        uint reasonMask, long stopAtUsn, Func<UsnChange, bool> onRecord,
        out long endUsn, out string? error)
    {
        // 先用 V0（40 字节）请求。若卷上出现 V4（128 位 FRN）记录，内核会以
        // ERROR_INVALID_PARAMETER 拒绝 V0 请求；此时改用 V1（48 字节，显式声明
        // 支持到 V4）重试，避免整条增量路径退化成数十秒~数分钟的全量扫描。
        if (ReadChangesAttempt(volume, journalId, startUsn, reasonMask, stopAtUsn, onRecord,
                useV1: false, out endUsn, out error, out int records))
            return true;
        if (records != 0) return false;
        return ReadChangesAttempt(volume, journalId, startUsn, reasonMask, stopAtUsn, onRecord,
            useV1: true, out endUsn, out error, out _);
    }

    private static bool ReadChangesAttempt(SafeFileHandle volume, ulong journalId, long startUsn,
        uint reasonMask, long stopAtUsn, Func<UsnChange, bool> onRecord, bool useV1,
        out long endUsn, out string? error, out int records)
    {
        endUsn = startUsn;
        error = null;
        records = 0;
        const int chunk = 1 << 20;
        int inSize = useV1
            ? Marshal.SizeOf<READ_USN_JOURNAL_DATA_V1>()
            : Marshal.SizeOf<READ_USN_JOURNAL_DATA_V0>();
        IntPtr inBuf = Marshal.AllocHGlobal(inSize);
        IntPtr outBuf = Marshal.AllocHGlobal(chunk);
        try
        {
            if (useV1)
            {
                Marshal.StructureToPtr(new READ_USN_JOURNAL_DATA_V1
                {
                    StartUsn = startUsn,
                    ReasonMask = reasonMask,
                    ReturnOnlyOnClose = 0,
                    Timeout = 0,
                    BytesToRead = (ulong)chunk,
                    UsnJournalID = journalId,
                    MinMajorVersion = 2,
                    MaxMajorVersion = 4,
                }, inBuf, false);
            }
            else
            {
                Marshal.StructureToPtr(new READ_USN_JOURNAL_DATA_V0
                {
                    StartUsn = startUsn,
                    ReasonMask = reasonMask,
                    ReturnOnlyOnClose = 0,
                    Timeout = 0,
                    BytesToRead = (ulong)chunk,
                    UsnJournalID = journalId,
                }, inBuf, false);
            }

            long cursor = startUsn;
            while (true)
            {
                if (!DeviceIoControl(volume, FsctlReadUsnJournal, inBuf, inSize,
                        outBuf, chunk, out int got, IntPtr.Zero))
                {
                    error = $"win32={Marshal.GetLastWin32Error()} startUsn={cursor} stopAtUsn={stopAtUsn} v1={useV1}";
                    return false;
                }
                if (got < 8)
                {
                    error = $"short={got} startUsn={cursor} stopAtUsn={stopAtUsn} v1={useV1}";
                    return false;
                }
                long nextUsn = Marshal.ReadInt64(outBuf, 0);
                int pos = 8;
                while (pos + 4 <= got)
                {
                    int recLen = Marshal.ReadInt32(outBuf, pos);
                    if (recLen <= 0 || pos + recLen > got) break;
                    UsnChange? ch = ParseRecord(outBuf + pos, recLen);
                    if (ch.HasValue)
                    {
                        records++;
                        if (!onRecord(ch.Value))
                        {
                            endUsn = nextUsn;
                            error = "classifier-need-full";
                            return false;
                        }
                    }
                    pos += recLen;
                }
                if (nextUsn <= cursor) { endUsn = nextUsn; return true; }
                // 到达"开始读那一刻的日志尾部"就停：再往后就是在追一个永远在长的尾巴。
                if (nextUsn >= stopAtUsn) { endUsn = nextUsn; return true; }
                cursor = nextUsn;
                Marshal.WriteInt64(inBuf, 0, nextUsn);
            }
        }
        finally
        {
            Marshal.FreeHGlobal(inBuf);
            Marshal.FreeHGlobal(outBuf);
        }
    }

    /// <summary>按主版本解析 V2/V3/V4 记录；V4 的 128 位 FileId 取低 64 位（NTFS FRN）。</summary>
    private static UsnChange? ParseRecord(IntPtr p, int recLen)
    {
        if (recLen < 8) return null;
        ushort major = (ushort)Marshal.ReadInt16(p, 2);
        ulong frn, parent;
        int nameOff, nameLen; uint reason, attrs; long usn;
        if (major == 4)
        {
            // USN_RECORD_V4：FileReferenceNumber/ParentFileReferenceNumber 为 FILE_ID_128（16B）。
            if (recLen < 0x50) return null;
            frn = (ulong)Marshal.ReadInt64(p, 8);          // FILE_ID_128 低 8 字节 = FRN
            parent = (ulong)Marshal.ReadInt64(p, 24);
            usn = Marshal.ReadInt64(p, 40);
            reason = (uint)Marshal.ReadInt32(p, 56);
            attrs = (uint)Marshal.ReadInt32(p, 68);
            nameLen = (ushort)Marshal.ReadInt16(p, 72);
            nameOff = (ushort)Marshal.ReadInt16(p, 74);
        }
        else if (major is 2 or 3)
        {
            if (recLen < 0x40) return null;
            frn = (ulong)Marshal.ReadInt64(p, 8);
            parent = (ulong)Marshal.ReadInt64(p, 16);
            usn = Marshal.ReadInt64(p, 24);
            reason = (uint)Marshal.ReadInt32(p, 40);
            attrs = (uint)Marshal.ReadInt32(p, 52);
            nameLen = (ushort)Marshal.ReadInt16(p, 56);
            nameOff = (ushort)Marshal.ReadInt16(p, 58);
        }
        else return null;
        if (nameOff + nameLen > recLen || nameLen % 2 != 0 || nameOff < 8) return null;
        string name = Marshal.PtrToStringUni(p + nameOff, nameLen / 2) ?? "";
        return new UsnChange
        {
            Frn = frn, ParentFrn = parent, Usn = usn,
            Reason = reason, Attributes = attrs, Name = name,
        };
    }

    // ── P/Invoke ──

    [StructLayout(LayoutKind.Sequential)]
    private struct USN_JOURNAL_DATA_V2
    {
        public ulong UsnJournalID;
        public long FirstUsn;
        public long NextUsn;
        public long LowestValidUsn;
        public long MaxUsn;
        public long MaximumSize;
        public long AllocationDelta;
        public ulong UsnJournalIDExtent;
        public long SupportedRangeRecords;
        public long MinimumSupportedMajorVersion;
        public long MaximumSupportedMajorVersion;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct READ_USN_JOURNAL_DATA_V0
    {
        public long StartUsn;
        public uint ReasonMask;
        public uint ReturnOnlyOnClose;
        public ulong Timeout;
        public ulong BytesToRead;
        public ulong UsnJournalID;
    }

    /// <summary>V1 比 V0 多 Min/MaxMajorVersion：显式声明愿意接收 V2~V4 记录。
    /// V0 请求在产生 V4（128 位 FRN）记录的卷上会被内核以 ERROR_INVALID_PARAMETER 拒绝。</summary>
    [StructLayout(LayoutKind.Sequential)]
    private struct READ_USN_JOURNAL_DATA_V1
    {
        public long StartUsn;
        public uint ReasonMask;
        public uint ReturnOnlyOnClose;
        public ulong Timeout;
        public ulong BytesToRead;
        public ulong UsnJournalID;
        public ushort MinMajorVersion;
        public ushort MaxMajorVersion;
    }

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern SafeFileHandle CreateFileW(string name, uint access, uint share,
        IntPtr sa, uint creation, uint flags, IntPtr templateFile);

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool DeviceIoControl(SafeFileHandle h, uint code, IntPtr inBuf, int inSize,
        IntPtr outBuf, int outSize, out int bytesReturned, IntPtr overlapped);
}
