using System.Text;

namespace Pvf110.Core;

/// <summary>
/// Pvf110 HASH 段：与 ProtectedNKPI 共用同一条布局，只有段密钥不同。
///
/// 明文布局（与 NkpiHashTable 一致，逐字节自证由 CLI <c>hash-test</c> 在真实归档上执行）：
/// <code>
///   [pairCount][pairCount × (nameMagic, pathMagic)][uniqueCount][uniqueCount × magic]
/// </code>
/// 段加密：LCG，key = UTF-16 "HSrm" 派生 seed，inc = 0x00269EC3（与 header/group/body 同族）。
///
/// 与 Pvf110Crypto.KeyWords 的关系：本类只包一层语义命名，
/// 实际加解密仍由 <see cref="Pvf110Crypto.LcgDecryptKey"/> 完成（XOR 自反，加解密同函数）。
/// </summary>
public static class Pvf110HashTable
{
    /// <summary>无路径（根目录文件）的 sentinel，与 NkpiHashTable.NullPath 相同。</summary>
    public const uint NullPath = 0xFFFFFFFFu;

    /// <summary>Pvf110Crypto.KeyWords 中 HASH 段的词表键。</summary>
    public const string KeyLabel = "hash";

    public static byte[] Decrypt(byte[] encrypted) => Pvf110Crypto.LcgDecryptKey(encrypted, KeyLabel);

    public static byte[] Encrypt(byte[] plain) => Pvf110Crypto.LcgDecryptKey(plain, KeyLabel);

    /// <summary>读取 pairCount（明文前 4 字节）。越界抛出 <see cref="InvalidDataException"/>。</summary>
    public static int ReadPairCount(byte[] plain)
    {
        if (plain.Length < 8) throw new InvalidDataException("Pvf110 hash plaintext too small");
        int pairCount = BitConverter.ToInt32(plain, 0);
        if (pairCount < 0 || 4L + (long)pairCount * 8 + 4 > plain.Length)
            throw new InvalidDataException($"Pvf110 hash pairCount {pairCount} out of bounds");
        return pairCount;
    }

    /// <summary>读取 pairs（名称池 magic 对）。</summary>
    public static List<(uint name, uint path)> ReadPairs(byte[] plain)
    {
        int pairCount = ReadPairCount(plain);
        var pairs = new List<(uint name, uint path)>(pairCount);
        for (int i = 0; i < pairCount; i++)
        {
            uint name = BitConverter.ToUInt32(plain, 4 + i * 8);
            uint path = BitConverter.ToUInt32(plain, 4 + i * 8 + 4);
            pairs.Add((name, path));
        }
        return pairs;
    }

    /// <summary>读取尾部唯一 magic 计数。</summary>
    public static int ReadUniqueCount(byte[] plain)
    {
        int pairCount = ReadPairCount(plain);
        return BitConverter.ToInt32(plain, 4 + pairCount * 8);
    }

    /// <summary>
    /// 构建 HASH 明文。布局与排序规则复用 ProtectedNKPI 已逆向确认的实现，
    /// 保证同一 pairs 输入总是产生逐字节相同的输出。
    /// </summary>
    public static byte[] BuildPlainText(
        IReadOnlyList<(uint name, uint path)> pairs,
        byte[] utf8Pool,
        byte[] utf16Pool)
        => NkpiHashTable.BuildPlainText(pairs, utf8Pool, utf16Pool);

    /// <summary>
    /// 结构自证：解密明文 → 按其 pairs 重建 → 逐字节比较。
    /// mismatch=0 表示布局与排序算法完全复现真实归档。
    /// </summary>
    public static (int pairCount, int uniqueCount, long mismatchBytes, long firstMismatch) SelfTest(
        byte[] decryptedPlain,
        byte[] utf8Pool,
        byte[] utf16Pool)
        => NkpiHashTable.SelfTest(decryptedPlain, utf8Pool, utf16Pool);

    /// <summary>
    /// 增量构建：保留既有 pair、尾表身份和同文 winner，按客户端 UTF-16 ordinal
    /// 排序插入新身份。调用方须把文件表指向客户端会选中的 magic。
    /// </summary>
    public static byte[] AppendPairs(
        byte[] originalPlain,
        IReadOnlyList<(uint name, uint path)> newPairs,
        byte[] utf8Pool,
        byte[] utf16Pool)
    {
        if (newPairs.Count == 0) return (byte[])originalPlain.Clone();

        var index = new ClientIndex(originalPlain, utf8Pool, utf16Pool);
        foreach ((uint name, uint path) in newPairs)
        {
            if (index.ResolveOrInsert(name) != name ||
                (path != NullPath && index.ResolveOrInsert(path) != path))
                throw new InvalidDataException("new pair does not use the client-selected name identity");
            index.AppendUnique(name, path);
        }
        return index.Build();
    }

    /// <summary>保留原 pair 顺序、尾部魔数及同文首项，按客户端 ordinal 查询和插入。</summary>
    public sealed class ClientIndex
    {
        private readonly byte[] utf8;
        private readonly byte[] utf16;
        private readonly List<(uint name, uint path)> pairs;
        private readonly List<uint> tail;
        private readonly byte[] remainder;
        private readonly Dictionary<ulong, int> pairCounts = new();
        private readonly Dictionary<uint, string> insertedValues = new();

        public ClientIndex(byte[] originalPlain, byte[] utf8Pool, byte[] utf16Pool)
        {
            utf8 = utf8Pool;
            utf16 = utf16Pool;
            pairs = ReadPairs(originalPlain);
            int count = ReadUniqueCount(originalPlain);
            int start = checked(8 + pairs.Count * 8);
            if (count < 0 || (long)start + (long)count * 4 > originalPlain.Length)
                throw new InvalidDataException("Pvf110 hash tail exceeds plaintext length");
            tail = new List<uint>(count);
            var seen = new HashSet<uint>();
            string? previous = null;
            for (int i = 0; i < count; i++)
            {
                uint magic = BitConverter.ToUInt32(originalPlain, start + i * 4);
                if (magic == NullPath || !seen.Add(magic))
                    throw new InvalidDataException($"invalid or duplicate hash tail magic at {i}");
                string value = Resolve(magic);
                if (previous != null && string.CompareOrdinal(previous, value) > 0)
                    throw new InvalidDataException($"hash tail is not client ordinal sorted at {i}");
                previous = value;
                tail.Add(magic);
            }
            remainder = originalPlain.AsSpan(checked(start + count * 4)).ToArray();
            foreach (var pair in pairs)
            {
                ulong key = Key(pair.name, pair.path);
                pairCounts.TryGetValue(key, out int n);
                pairCounts[key] = checked(n + 1);
            }
        }

        private static ulong Key(uint name, uint path) => ((ulong)path << 32) | name;

        private string Resolve(uint magic)
        {
            if (insertedValues.TryGetValue(magic, out string? cached)) return cached;
            if (magic == NullPath) throw new InvalidDataException("null path has no name");
            if ((magic & 1) == 0)
            {
                long posLong = magic >> 1;
                if (posLong >= utf8.Length) throw new InvalidDataException("UTF-8 name offset out of range");
                int pos = (int)posLong;
                int end = Array.IndexOf(utf8, (byte)0, pos);
                if (end < 0) throw new InvalidDataException("unterminated UTF-8 name");
                return Encoding.UTF8.GetString(utf8, pos, end - pos);
            }
            long pos16Long = (long)(magic >> 1) * 2;
            if (pos16Long + 1 >= utf16.Length) throw new InvalidDataException("UTF-16 name offset out of range");
            int pos16 = (int)pos16Long, end16 = pos16;
            while (end16 + 1 < utf16.Length && (utf16[end16] != 0 || utf16[end16 + 1] != 0)) end16 += 2;
            if (end16 + 1 >= utf16.Length) throw new InvalidDataException("unterminated UTF-16 name");
            var chars = new char[(end16 - pos16) / 2];
            for (int i = 0; i < chars.Length; i++)
                chars[i] = (char)(utf16[pos16 + i * 2] | (utf16[pos16 + i * 2 + 1] << 8));
            return new string(chars);
        }

        /// <summary>返回已有同文首项；缺失时按 ordinal 插入新 magic。</summary>
        public uint ResolveOrInsert(uint candidate)
        {
            string value = Resolve(candidate);
            int lo = 0, hi = tail.Count;
            while (lo < hi)
            {
                int mid = lo + (hi - lo) / 2;
                if (string.CompareOrdinal(Resolve(tail[mid]), value) < 0) lo = mid + 1;
                else hi = mid;
            }
            if (lo < tail.Count && string.Equals(Resolve(tail[lo]), value, StringComparison.Ordinal)) return tail[lo];
            tail.Insert(lo, candidate);
            insertedValues[candidate] = value;
            return candidate;
        }

        public void ReplaceUnique(uint oldName, uint oldPath, uint newName, uint newPath)
        {
            ulong oldKey = Key(oldName, oldPath), newKey = Key(newName, newPath);
            if (!pairCounts.TryGetValue(oldKey, out int oldCount) || oldCount != 1)
                throw new InvalidDataException("old hash pair is missing or not unique");
            if (oldKey != newKey && pairCounts.ContainsKey(newKey))
                throw new InvalidDataException("new hash pair already exists");
            int position = pairs.FindIndex(p => p.name == oldName && p.path == oldPath);
            if (position < 0) throw new InvalidDataException("old hash pair missing");
            pairs[position] = (newName, newPath);
            pairCounts.Remove(oldKey);
            pairCounts[newKey] = 1;
        }

        public void AppendUnique(uint name, uint path)
        {
            ulong key = Key(name, path);
            if (pairCounts.ContainsKey(key)) throw new InvalidDataException("new hash pair already exists");
            pairs.Add((name, path));
            pairCounts[key] = 1;
        }

        public byte[] Build()
        {
            using var ms = new MemoryStream();
            Write(ms, pairs.Count);
            foreach (var pair in pairs) { Write(ms, unchecked((int)pair.name)); Write(ms, unchecked((int)pair.path)); }
            Write(ms, tail.Count);
            foreach (uint magic in tail) Write(ms, unchecked((int)magic));
            ms.Write(remainder, 0, remainder.Length);
            return ms.ToArray();
        }
    }

    /// <summary>
    /// 追加后校验：既有 pair 全部保留且顺序不变，既有尾部 magic 全部保留，入口条目数一致。
    /// 返回 null 表示通过，否则返回失败原因。
    /// </summary>
    public static string? VerifyAppend(
        byte[] originalPlain,
        byte[] rebuiltPlain,
        IReadOnlyList<(uint name, uint path)> appendedPairs,
        int expectedPairCount)
    {
        int beforeCount = ReadPairCount(originalPlain);
        int afterCount = ReadPairCount(rebuiltPlain);
        if (afterCount != expectedPairCount)
            return $"pairCount {afterCount} != expected {expectedPairCount}";
        List<(uint name, uint path)> before = ReadPairs(originalPlain);
        List<(uint name, uint path)> after = ReadPairs(rebuiltPlain);
        for (int i = 0; i < beforeCount; i++)
        {
            if (before[i] != after[i])
                return $"existing pair {i} changed: ({before[i].name:X8},{before[i].path:X8}) -> ({after[i].name:X8},{after[i].path:X8})";
        }
        for (int i = 0; i < appendedPairs.Count; i++)
        {
            if (after[beforeCount + i] != appendedPairs[i])
                return $"appended pair {i} mismatch";
        }
        int beforeUnique = ReadUniqueCount(originalPlain);
        int afterUnique = ReadUniqueCount(rebuiltPlain);
        int tailStartBefore = 4 + beforeCount * 8 + 4;
        int tailStartAfter = 4 + afterCount * 8 + 4;
        var afterSet = new HashSet<uint>();
        for (int i = 0; i < afterUnique; i++)
            afterSet.Add(BitConverter.ToUInt32(rebuiltPlain, tailStartAfter + i * 4));
        for (int i = 0; i < beforeUnique; i++)
        {
            uint m = BitConverter.ToUInt32(originalPlain, tailStartBefore + i * 4);
            if (!afterSet.Contains(m)) return $"original tail magic {m:X8} lost after append";
        }
        return null;
    }

    private static void Write(Stream s, int v)
    {
        byte[] b = BitConverter.GetBytes(v);
        s.Write(b, 0, b.Length);
    }
}
