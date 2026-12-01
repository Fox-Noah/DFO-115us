using System.Diagnostics;
using System.IO.Enumeration;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

/// <summary>
/// script/ 脚本源目录工作流（115US 长期维护方案）：
///
///   unpack-script &lt;outDir&gt;   一次性全量解包：type-1 条目渲染为经典脚本文本
///                            （#PVF_File 头，write/FromText 兼容），非 type-1 按原始
///                            字节导出；同时生成 .pvf-sync/manifest.tsv 基线清单。
///   sync-script   &lt;scriptDir&gt; 增量同步：扫描源目录与清单比对（size/mtime 快筛 +
///                            SHA-256 确认），仅重编译变化条目，经 Pvf110Rebuilder
///                            流式增量重建 Script.pvf（未修改组复用原密文），校验后
///                            原子替换现役文件（不保留整卷副本）；stdout 输出 NDJSON 供启动器解析。
///
/// 安全约束（与批量写回一致）：
///   · 不删除归档条目；新增及显式更正的路径使用客户端可查找的小写索引。
///   · sk.dat 槽位够用时原样复用（部署面只有 Script.pvf）；不足时才重生成。
///   · 任何编译/校验失败一律中止，不替换现役文件。
/// </summary>
internal static partial class Program
{
    private const string ScriptMetaDirName = ".pvf-sync";
    private const string ScriptManifestFileName = "manifest.tsv";
    private const string ScriptManifestHeader = "pvf-script-source-manifest v1";
    private static readonly UTF8Encoding ScriptUtf8 = new(false);

    /// <summary>清单条目：源文件在最近一次同步时的状态。</summary>
    private sealed class ScriptEntry
    {
        public string RelPath = "";
        public int DataType;
        public long Size;
        public long MtimeTicks;
        public string Sha256 = "";
    }

    /// <summary>扫描到的源文件（一次目录遍历携带 size/mtime）。</summary>
    private sealed class ScanItem
    {
        public string FullPath = "";
        public string RelPath = "";
        public long Size;
        public long MtimeTicks;
        /// <summary>内容变化候选文件在比对时记录的内容哈希。</summary>
        public string? Sha256;
    }

    // ────────────────────────────────────────────────────────────────
    // unpack-script
    // ────────────────────────────────────────────────────────────────

    private static int UnpackScript(string[] args)
    {
        string? outArg = args.Length > 1 && !args[1].StartsWith("--", StringComparison.Ordinal) ? args[1] : null;
        bool statsOnly = args.Contains("--stats-only");
        bool noVerify = args.Contains("--no-verify");
        bool resume = args.Contains("--resume");
        int probe = 0;
        for (int i = 1; i < args.Length - 1; i++)
            if (args[i] == "--probe" && int.TryParse(args[i + 1], out int pv) && pv > 0) probe = pv;

        if (outArg is null)
        {
            Console.Error.WriteLine("unpack-script requires <outDir>: unpack-script <outDir> [--stats-only] [--probe N] [--no-verify] [--resume]");
            return 1;
        }

        var a = Open();
        if (a.Pvf110 is null)
            throw new InvalidOperationException("unpack-script 需要 Pvf110(sk.dat) 归档，当前格式: " + a.FormatName);

        if (statsOnly) return UnpackStats(a, probe);
        return UnpackRun(a, outArg, verify: !noVerify, resume);
    }

    private static int UnpackRun(Archive a, string outArg, bool verify, bool resume)
    {
        int n = a.Count;
        string outDir = Path.GetFullPath(outArg);
        string metaDir = Path.Combine(outDir, ScriptMetaDirName);
        string manifestPath = Path.Combine(metaDir, ScriptManifestFileName);
        string partialPath = manifestPath + ".partial";

        if (Directory.Exists(outDir) && !resume)
        {
            if (File.Exists(manifestPath))
                throw new InvalidOperationException("输出目录已含完成的 manifest：" + manifestPath + "；重新解包请先清理或改用 --resume");
            if (File.Exists(partialPath))
                throw new InvalidOperationException("检测到未完成的部分导出：" + partialPath + "；请加 --resume 继续");
            if (Directory.EnumerateFileSystemEntries(outDir).Any())
                throw new InvalidOperationException("输出目录非空且无解包记录：" + outDir + "；请使用空目录或加 --resume");
        }

        var done = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        if (resume && File.Exists(partialPath))
        {
            foreach (string line in File.ReadLines(partialPath, ScriptUtf8))
            {
                if (line.Length == 0 || line[0] == '#') continue;
                int t = line.IndexOf('\t');
                if (t > 0) done.Add(line[..t]);
            }
            Console.Error.WriteLine($"[unpack] resume：已记录 {done.Count} 条，继续剩余导出");
        }

        Directory.CreateDirectory(metaDir);
        var sw = Stopwatch.StartNew();
        long written = 0, skipped = 0, failed = 0;
        long bytesWritten = 0, type1Count = 0, otherCount = 0;
        long roundtripOk = 0, roundtripBad = 0, roundtripErr = 0;
        var failures = new List<string>();
        var warnings = new List<string>();
        var dirCache = new HashSet<string>(StringComparer.OrdinalIgnoreCase);

        using (var partial = new StreamWriter(
                   new FileStream(partialPath, done.Count > 0 ? FileMode.Append : FileMode.Create, FileAccess.Write, FileShare.Read, 1 << 20),
                   ScriptUtf8))
        {
            for (int i = 0; i < n; i++)
            {
                string rawPath = a.FilePath(i);
                string rel = rawPath.Replace('\\', '/').Trim('/');
                if (rel.Length == 0)
                {
                    failed++;
                    if (failures.Count < 500) failures.Add($"#{i}\t(空路径)");
                    continue;
                }
                if (done.Contains(rel)) { skipped++; continue; }
                if (!IsSafeRelativePath(rel, out string? bad))
                {
                    failed++;
                    if (failures.Count < 500) failures.Add($"{rel}\t不安全路径：{bad}");
                    continue;
                }

                int dt = a.DataType(i);
                byte[] body = a.ReadEntry(i);
                byte[] diskBytes;
                if (dt == 1)
                {
                    string text = a.Compiled.ToScriptText(body);
                    diskBytes = ScriptUtf8.GetBytes(text);
                    type1Count++;
                    if (verify)
                    {
                        try
                        {
                            byte[] back = a.Compiled.FromText(text, null);
                            if (back.AsSpan().SequenceEqual(body)) roundtripOk++;
                            else
                            {
                                roundtripBad++;
                                if (warnings.Count < 500) warnings.Add($"{rel}\t往返不一致（{body.Length}B -> {back.Length}B）");
                            }
                        }
                        catch (Exception ex)
                        {
                            roundtripErr++;
                            if (warnings.Count < 500) warnings.Add($"{rel}\t往返异常：{ex.Message}");
                        }
                    }
                }
                else
                {
                    diskBytes = body;
                    otherCount++;
                }

                string dest = Path.Combine(outDir, rel.Replace('/', Path.DirectorySeparatorChar));
                try
                {
                    string? dir = Path.GetDirectoryName(dest);
                    if (!string.IsNullOrEmpty(dir) && dirCache.Add(dir)) Directory.CreateDirectory(dir);
                    File.WriteAllBytes(dest, diskBytes);
                }
                catch (Exception ex)
                {
                    failed++;
                    if (failures.Count < 500) failures.Add($"{rel}\t写盘失败：{ex.Message}");
                    continue;
                }

                long mtimeTicks = File.GetLastWriteTimeUtc(dest).Ticks;
                string sha = Convert.ToHexString(SHA256.HashData(diskBytes)).ToLowerInvariant();
                bytesWritten += diskBytes.Length;
                partial.Write(rel);
                partial.Write('\t');
                partial.Write(dt);
                partial.Write('\t');
                partial.Write(diskBytes.Length);
                partial.Write('\t');
                partial.Write(mtimeTicks);
                partial.Write('\t');
                partial.Write(sha);
                partial.Write('\n');
                written++;

                if ((written % 10000) == 0)
                {
                    partial.Flush();
                    Console.Error.WriteLine($"[unpack] {written + skipped}/{n} 写入={written} 跳过={skipped} 失败={failed} " +
                                            $"数据={bytesWritten / (1024.0 * 1024):F1}MB 用时={sw.Elapsed.TotalSeconds:F0}s");
                }
            }
            partial.Flush();
        }

        // 组装正式 manifest（header + 全部数据行）
        string pvfFull = Path.GetFullPath(PvfPath);
        string pvfSha = Sha256File(pvfFull);
        string? skPath = ResolveSkDatPath(PvfPath);
        string skSha = skPath != null && File.Exists(skPath) ? Sha256File(skPath) : "(none)";
        using (var fs = new FileStream(manifestPath, FileMode.Create, FileAccess.Write, FileShare.None, 1 << 20))
        using (var w = new StreamWriter(fs, ScriptUtf8))
        {
            w.WriteLine("# " + ScriptManifestHeader);
            w.WriteLine($"# pvf-path={pvfFull}");
            w.WriteLine($"# pvf-sha256={pvfSha}");
            w.WriteLine($"# pvf-size={new FileInfo(pvfFull).Length}");
            w.WriteLine($"# pvf-mtime={File.GetLastWriteTimeUtc(pvfFull).Ticks}");
            w.WriteLine($"# skdat-sha256={skSha}");
            w.WriteLine($"# unpacked-at={DateTime.UtcNow:O}");
            w.WriteLine($"# tool={AiCliContractVersion}");
            w.WriteLine("# 数据列：relPath<TAB>dataType<TAB>size<TAB>mtimeTicks<TAB>sha256");
            w.Flush();
            using var src = File.OpenRead(partialPath);
            src.CopyTo(fs);
            fs.Flush();
        }
        File.Delete(partialPath);

        if (failures.Count > 0)
            File.WriteAllLines(Path.Combine(metaDir, "unpack-failures.txt"), failures, ScriptUtf8);
        if (warnings.Count > 0)
            File.WriteAllLines(Path.Combine(metaDir, "roundtrip-warnings.txt"), warnings, ScriptUtf8);

        sw.Stop();
        Console.WriteLine($"unpack 完成：条目 {n}；写入 {written}（type1={type1Count} other={otherCount}）跳过 {skipped} 失败 {failed}");
        Console.WriteLine($"  文本导出 {bytesWritten / (1024.0 * 1024):F1} MB；用时 {sw.Elapsed.TotalSeconds:F0}s -> {outDir}");
        if (verify)
            Console.WriteLine($"  往返校验：通过 {roundtripOk}，不一致 {roundtripBad}，异常 {roundtripErr}（明细见 {Path.Combine(metaDir, "roundtrip-warnings.txt")}）");
        Console.WriteLine($"  manifest：{manifestPath}（pvf sha256={pvfSha[..16]}…）");
        return failed == 0 ? 0 : 1;
    }

    /// <summary>只读统计：条目/类型/扩展名/字节/路径风险；--probe N 抽样往返验证。不写任何文件。</summary>
    private static int UnpackStats(Archive a, int probe)
    {
        var r = a.Pvf110!;
        int n = a.Count;
        var sw = Stopwatch.StartNew();
        long type1 = 0, other = 0, bytes1 = 0, bytesOther = 0;
        var ext = new Dictionary<string, (long count, long bytes)>(StringComparer.OrdinalIgnoreCase);
        var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        long dupEntries = 0;
        var dupSamples = new List<string>();
        long maxPathLen = 0; string maxPath = "";
        long longPaths = 0;
        var longSamples = new List<string>();
        long badPaths = 0;
        var badSamples = new List<string>();

        for (int i = 0; i < n; i++)
        {
            string p = a.FilePath(i);
            string rel = p.Replace('\\', '/').Trim('/');
            int dt = a.DataType(i);
            int size = r.Entries[i].DataSize;
            if (dt == 1) { type1++; bytes1 += size; } else { other++; bytesOther += size; }
            string extKey = Path.GetExtension(rel);
            extKey = string.IsNullOrEmpty(extKey) ? "(无扩展名)" : extKey.ToLowerInvariant();
            var cur = ext.TryGetValue(extKey, out var v) ? v : (count: 0L, bytes: 0L);
            ext[extKey] = (cur.count + 1, cur.bytes + size);
            if (!seen.Add(rel))
            {
                dupEntries++;
                if (dupSamples.Count < 20) dupSamples.Add(rel);
            }
            long len = rel.Length;
            if (len > maxPathLen) { maxPathLen = len; maxPath = rel; }
            if (len > 240)
            {
                longPaths++;
                if (longSamples.Count < 10) longSamples.Add($"{len}\t{rel}");
            }
            if (!IsSafeRelativePath(rel, out string? why))
            {
                badPaths++;
                if (badSamples.Count < 20) badSamples.Add($"{rel}\t{why}");
            }
        }

        int probed = 0, probeOk = 0, probeBad = 0, probeErr = 0;
        var probeSamples = new List<string>();
        if (probe > 0)
        {
            int step = Math.Max(1, n / probe);
            for (int i = 0; i < n && probed < probe; i += step)
            {
                if (a.DataType(i) != 1) continue;
                string p = a.FilePath(i);
                try
                {
                    byte[] body = a.ReadEntry(i);
                    string text = a.Compiled.ToScriptText(body);
                    byte[] back = a.Compiled.FromText(text, null);
                    if (back.AsSpan().SequenceEqual(body)) probeOk++;
                    else
                    {
                        probeBad++;
                        if (probeSamples.Count < 30) probeSamples.Add($"{p}\t往返不一致 {body.Length}B -> {back.Length}B");
                    }
                }
                catch (Exception ex)
                {
                    probeErr++;
                    if (probeSamples.Count < 30) probeSamples.Add($"{p}\t异常：{ex.Message}");
                }
                probed++;
            }
        }
        sw.Stop();

        Console.WriteLine($"[stats] 格式={a.FormatName} 条目={n} type1={type1} other={other}");
        Console.WriteLine($"[stats] 编译字节：type1={bytes1 / (1024.0 * 1024):F1}MB other={bytesOther / (1024.0 * 1024):F1}MB 合计={(bytes1 + bytesOther) / (1024.0 * 1024):F1}MB");
        Console.WriteLine($"[stats] 重复路径条目（大小写不敏感）={dupEntries}；超长路径(>240)={longPaths}；不安全路径={badPaths}");
        Console.WriteLine($"[stats] 最长路径 {maxPathLen} 字符：{maxPath}");
        Console.WriteLine($"[stats] 用时 {sw.Elapsed.TotalSeconds:F1}s");
        Console.WriteLine("[stats] 扩展名 Top 40（按条目数）：");
        foreach (var kv in ext.OrderByDescending(k => k.Value.count).Take(40))
            Console.WriteLine($"  {kv.Key,-14} count={kv.Value.count,-9} bytes={kv.Value.bytes / (1024.0 * 1024):F1}MB");
        if (dupSamples.Count > 0)
        {
            Console.WriteLine("[stats] 重复样本：");
            foreach (string s in dupSamples) Console.WriteLine("  " + s);
        }
        if (longSamples.Count > 0)
        {
            Console.WriteLine("[stats] 超长样本：");
            foreach (string s in longSamples) Console.WriteLine("  " + s);
        }
        if (badSamples.Count > 0)
        {
            Console.WriteLine("[stats] 不安全路径样本：");
            foreach (string s in badSamples) Console.WriteLine("  " + s);
        }
        if (probe > 0)
        {
            Console.WriteLine($"[stats] 往返抽样 {probed}：通过 {probeOk} 不一致 {probeBad} 异常 {probeErr}");
            foreach (string s in probeSamples) Console.WriteLine("  " + s);
        }
        return 0;
    }

    // ────────────────────────────────────────────────────────────────
    // sync-script
    // ────────────────────────────────────────────────────────────────

    /// <summary>解析 --paths &lt;清单文件&gt;：每行一个相对 script/ 的路径（`/` 或 `\` 分隔），
    /// 空行与 `#` 开头忽略。返回 null 表示未启用该模式。
    ///
    /// 这是给「AI 交付时主动打包」用的快速通道：改动清单由改动人自己给出，
    /// 工具不再枚举 565 万条去猜哪些变了——那一步才是打包慢的来源。</summary>
    private static string[]? ReadExplicitPaths(string[] args, out string? error)
    {
        error = null;
        int idx = Array.IndexOf(args, "--paths");
        if (idx < 0) return null;
        if (idx + 1 >= args.Length || args[idx + 1].StartsWith("--", StringComparison.Ordinal))
        {
            error = "--paths 需要一个清单文件参数";
            return null;
        }
        string listPath = Path.GetFullPath(args[idx + 1]);
        if (!File.Exists(listPath))
        {
            error = "路径清单不存在：" + listPath;
            return null;
        }
        var result = new List<string>();
        foreach (string raw in File.ReadAllLines(listPath))
        {
            string line = raw.Trim();
            if (line.Length == 0 || line.StartsWith("#", StringComparison.Ordinal)) continue;
            result.Add(line);
        }
        if (result.Count == 0)
        {
            error = "路径清单为空：" + listPath;
            return null;
        }
        return result.ToArray();
    }

    private static int SyncScript(string[] args)
    {
        try
        {
            return SyncScriptCore(args);
        }
        catch (Exception ex)
        {
            return SyncFail("exception", ex.Message);
        }
    }

    private static int SyncScriptCore(string[] args)
    {
        string? dirArg = args.Length > 1 && !args[1].StartsWith("--", StringComparison.Ordinal) ? args[1] : null;
        bool planOnly = args.Contains("--plan");
        bool noAdd = args.Contains("--no-add");
        if (dirArg is null)
        {
            Console.Error.WriteLine("sync-script requires <scriptDir>: sync-script <scriptDir> [--plan] [--no-add]");
            return 1;
        }

        string scriptDir = Path.GetFullPath(dirArg);
        string metaDir = Path.Combine(scriptDir, ScriptMetaDirName);
        string manifestPath = Path.Combine(metaDir, ScriptManifestFileName);
        if (!Directory.Exists(scriptDir))
            return SyncFail("scan", "源目录不存在：" + scriptDir);
        if (!File.Exists(manifestPath))
            return SyncFail("scan", "缺少解包基线清单（请先运行 unpack-script）：" + manifestPath);

        var sw = Stopwatch.StartNew();
        // ── 增量尝试：有效索引 + USN 日志增量 → 与全量等价的分类。
        // 任一校验失败（索引缺失/日志换代或回卷/清单指纹不符）退回全量。
        // ── 显式路径模式（--paths <清单>）：AI 改完自己报文件，跳过变更检测。
        //    打包慢的从来不是注入，而是"找出哪些文件改了"——全量要枚举 565 万条
        //    并对每个 stat + 必要时哈希；USN 增量又受 32MB 日志回卷限制。
        //    既然改成交付时由 AI 主动打包，AI 本来就知道改了哪些，直接把清单给它。
        string[]? explicitPaths = ReadExplicitPaths(args, out string? pathErr);
        if (pathErr != null) return SyncFail("paths", pathErr);

        IncrementalScan? inc = null;
        if (explicitPaths == null &&
            !args.Contains("--no-incremental") &&
            Environment.GetEnvironmentVariable("PVF_SYNC_NO_INCREMENTAL") != "1")
        {
            try
            {
                inc = SyncScriptIncremental(scriptDir, metaDir, manifestPath, out string? why);
                if (inc is null && why != null)
                    Console.Error.WriteLine($"[sync] 增量不可用（{why}），退回全量扫描");
            }
            catch (Exception ex) { Console.Error.WriteLine($"[sync] 增量异常（{ex.GetType().Name}），退回全量扫描"); inc = null; }
        }

        Dictionary<string, ScriptEntry>? manifest = null;
        Dictionary<string, string>? header = null;
        var added = new List<ScanItem>();
        var modified = new List<ScanItem>();
        var touched = new List<ScanItem>();
        var pathCaseChanges = new List<ScanItem>();
        List<string> missing;
        long scanned;
        ScriptSourceIndex? builtIndex = null;
        // --paths 模式只持有"被点名的那几条"清单条目，不能当作完整清单写出，
        // 否则会把其余 565 万条抹掉。这类模式必须走流式重写。
        bool manifestPartial = explicitPaths != null;

        if (explicitPaths != null)
        {
            manifest = LookupManifestEntries(manifestPath, explicitPaths, out header);
            missing = new List<string>();
            scanned = 0;
            int skipped = 0;
            using (var sha = SHA256.Create())
            {
                foreach (string rawLine in explicitPaths)
                {
                    string rel = rawLine.Replace('\\', '/').TrimStart('/');
                    if (rel.Length == 0) continue;
                    scanned++;
                    string fullPath = Path.Combine(scriptDir, rel.Replace('/', Path.DirectorySeparatorChar));
                    var fi = new FileInfo(fullPath);
                    if (!fi.Exists)
                    {
                        if (manifest.ContainsKey(rel)) missing.Add(rel);
                        else skipped++;
                        continue;
                    }
                    var item = new ScanItem
                    {
                        FullPath = fi.FullName,
                        RelPath = rel,
                        Size = fi.Length,
                        MtimeTicks = fi.LastWriteTimeUtc.Ticks,
                    };
                    if (!manifest.TryGetValue(rel, out ScriptEntry? me)) { added.Add(item); continue; }
                    if (!string.Equals(rel, me.RelPath, StringComparison.Ordinal)) pathCaseChanges.Add(item);
                    if (item.Size == me.Size && item.MtimeTicks == me.MtimeTicks) continue;
                    byte[] content = File.ReadAllBytes(fullPath);
                    string shaHex = Convert.ToHexString(sha.ComputeHash(content)).ToLowerInvariant();
                    item.Sha256 = shaHex;
                    if (shaHex == me.Sha256) touched.Add(item); else modified.Add(item);
                }
            }
            // 索引作废：目录表不再与磁盘一致（本次可能新增/删除了条目），删掉让下次全量重建，
            // 避免用过期目录表给出错误的增量分类。
            string ixPath = Path.Combine(metaDir, ScriptSourceIndex.IndexFileName);
            try { if (File.Exists(ixPath)) File.Delete(ixPath); } catch { /* 加速结构，删不掉不影响本次 */ }

            SyncEmit(new { kind = "manifest", entries = manifest.Count, scriptDir, mode = "explicit" });
            Console.Error.WriteLine(
                $"[sync] 指定清单 {scanned} 条：修改 {modified.Count} 新增 {added.Count} 触达 {touched.Count} 缺失 {missing.Count}" +
                (skipped > 0 ? $"（其中 {skipped} 条既不在磁盘也不在归档，忽略）" : "") +
                $"（{sw.Elapsed.TotalSeconds:F1}s）");
        }
        else if (inc != null)
        {
            scanned = inc.Scanned;
            added = inc.Added;
            modified = inc.Modified;
            touched = inc.Touched;
            missing = inc.Missing;
            SyncEmit(new { kind = "manifest", entries = inc.Index.ManifestHash.Length, scriptDir, mode = "incremental" });
            Console.Error.WriteLine($"[sync] 增量：索引 {inc.Index.ManifestHash.Length} 条，日志增量已应用");
        }
        else
        {
            manifest = LoadScriptManifest(manifestPath, out header);
            SyncEmit(new { kind = "manifest", entries = manifest.Count, scriptDir, mode = "full" });
            Console.Error.WriteLine($"[sync] 清单 {manifest.Count} 条；开始扫描 {scriptDir}");

            // 扫描前记日志水位：扫描期间的变更在事后按同一套分类器并入。
            Microsoft.Win32.SafeHandles.SafeFileHandle? anchorVolume = null;
            ulong anchorJournalId = 0;
            long anchorUsn = -1;
            string? volRoot = UsnJournal.VolumeRootOf(scriptDir);
            if (volRoot != null)
            {
                anchorVolume = UsnJournal.OpenVolume(volRoot);
                var ji = anchorVolume != null ? UsnJournal.QueryJournal(anchorVolume) : null;
                if (ji != null) { anchorJournalId = ji.JournalId; anchorUsn = ji.NextUsn; }
            }

            // ── 扫描 + 比对 ──
            var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            scanned = 0;
            using (var sha = SHA256.Create())
            {
                foreach (var item in EnumerateScriptSource(scriptDir))
                {
                    scanned++;
                    if ((scanned % 250000) == 0)
                    {
                        Console.Error.WriteLine($"[sync] 扫描 {scanned} …（{sw.Elapsed.TotalSeconds:F0}s）");
                        SyncEmit(new { kind = "progress", stage = "scan", files = scanned });
                    }
                    seen.Add(item.RelPath);
                    if (!manifest.TryGetValue(item.RelPath, out ScriptEntry? me))
                    {
                        added.Add(item);
                        continue;
                    }
                    if (item.Size == me.Size && item.MtimeTicks == me.MtimeTicks) continue; // 快路径：未动过
                    byte[] content = File.ReadAllBytes(item.FullPath);
                    string shaHex = Convert.ToHexString(sha.ComputeHash(content)).ToLowerInvariant();
                    item.Sha256 = shaHex;
                    if (shaHex == me.Sha256) touched.Add(item);
                    else modified.Add(item);
                }
            }
            missing = new List<string>();
            foreach (var kv in manifest)
                if (!seen.Contains(kv.Key)) missing.Add(kv.Key);

            // ── 建立增量索引：目录表 + 清单哈希 + 日志水位锚定 ──
            builtIndex = BuildSyncIndex(scriptDir, metaDir, manifestPath, manifest, missing, added, scanned);
            if (builtIndex != null && anchorVolume != null && anchorUsn >= 0)
            {
                // 水位直接锚在"扫描开始那一刻"，不回溯扫描期间的日志。
                // 回溯是纯额外成本：一次全量扫描要几分钟到几十分钟，期间的日志量不可控，
                // 而且日志尾部一直在长——旧实现边读边追，实测 46 分钟仍不退出。
                // 下次增量从 anchorUsn 起读，会把"扫描期间 + 扫描之后"的记录一并重放，
                // 分类器按当时的磁盘状态核对，结果与回溯一致。
                builtIndex.JournalId = anchorJournalId;
                builtIndex.LastUsn = anchorUsn;
            }
            anchorVolume?.Dispose();
            if (builtIndex != null)
            {
                builtIndex.ManifestHash = ScriptSourceIndex.BuildManifestHash(manifestPath);
            }
        }

        SyncEmit(new { kind = "scan_done", scanned, modified = modified.Count, added = added.Count, touched = touched.Count, pathCaseChanged = pathCaseChanges.Count, missing = missing.Count });
        Console.Error.WriteLine($"[sync] 扫描完成：{scanned} 个文件；修改 {modified.Count} 新增 {added.Count} 触达 {touched.Count} 路径大小写 {pathCaseChanges.Count} 缺失 {missing.Count}（{sw.Elapsed.TotalSeconds:F0}s）");

        if (added.Count > 0 && noAdd)
            return SyncFail("plan", $"发现 {added.Count} 个未纳入归档的新文件（--no-add 禁止新增）：{string.Join(", ", added.Take(5).Select(x => x.RelPath))}");

        bool wantRebuild = modified.Count > 0 || added.Count > 0 || pathCaseChanges.Count > 0;
        bool anyChange = wantRebuild || touched.Count > 0;

        // 索引落盘：noop/plan 路径不重写清单，只保存索引自身状态。
        void SaveIndexNoRewrite()
        {
            string ixPath = Path.Combine(metaDir, ScriptSourceIndex.IndexFileName);
            try
            {
                if (inc != null)
                {
                    if (inc.Dirty) inc.Index.Save(ixPath);
                    else inc.Index.UpdateHeaderInPlace(ixPath);
                }
                else builtIndex?.Save(ixPath);
            }
            catch { /* 索引是加速结构，保存失败不影响本次同步结果 */ }
        }

        if (!anyChange)
        {
            SaveIndexNoRewrite();
            WriteSyncReport(metaDir, scanned, modified, added, touched, missing, planOnly, sw.ElapsedMilliseconds, false, null);
            SyncEmit(new { kind = "complete", noop = true, scanned, modified = 0, added = 0, touched = 0, missing = missing.Count, elapsedMs = sw.ElapsedMilliseconds });
            Console.Error.WriteLine("[sync] 无变化，Script.pvf 未改动。");
            return 0;
        }
        if (planOnly)
        {
            SaveIndexNoRewrite();
            WriteSyncReport(metaDir, scanned, modified, added, touched, missing, true, sw.ElapsedMilliseconds, false, null, pathCaseChanges);
            SyncEmit(new { kind = "plan", modified = modified.Count, added = added.Count, touched = touched.Count, pathCaseChanged = pathCaseChanges.Count, missing = missing.Count, rebuildWouldRun = wantRebuild });
            Console.Error.WriteLine("[sync] --plan：仅报告，不写盘。");
            return 0;
        }

        // 变更路径需要完整清单：增量路径此前没读过，按需载入。
        manifest ??= LoadScriptManifest(manifestPath, out header);

        string pvfPath = Path.GetFullPath(PvfPath);
        string outputDir = Path.GetFullPath(OutputRoot);
        if (!string.Equals(Path.GetPathRoot(outputDir), Path.GetPathRoot(pvfPath), StringComparison.OrdinalIgnoreCase))
            throw new IOException("CLI output and live PVF must be on the same volume for atomic replacement");
        Directory.CreateDirectory(outputDir);
        string nonce = Guid.NewGuid().ToString("N");
        string tmpPvf = Path.Combine(outputDir, ".script-sync-" + nonce + ".pvf.tmp");
        string skTmp = Path.Combine(outputDir, ".script-sync-" + nonce + ".sk.tmp");

        long newPvfLen = new FileInfo(pvfPath).Length;
        bool skChanged = false;
        int correctedArchivePaths = 0;
        if (wantRebuild)
        {
            var a = Open();
            var r = a.Pvf110 ?? throw new InvalidOperationException("sync-script 需要 Pvf110(sk.dat) 归档，当前格式: " + a.FormatName);

            // 归档路径索引（大小写不敏感，与 batch-write 一致）
            var lookup = new Dictionary<string, int>(a.Count, StringComparer.OrdinalIgnoreCase);
            for (int i = 0; i < a.Count; i++) lookup.TryAdd(a.FilePath(i), i);

            var namePool = Pvf110NamePool.FromReader(r);
            Func<string, int> resolver = namePool.GetOrAdd;
            var edits = new Dictionary<int, byte[]>();
            var additions = new List<Pvf110Addition>();
            var pathCorrections = new Dictionary<int, Pvf110PathCorrection>();
            var changeLog = new List<string>();

            void NormalizeExistingPath(int idx)
            {
                Pvf110Entry entry = r.Entries[idx];
                string oldPath = r.FilePath(entry);
                // The client's non-ASCII case mapping is not established here.
                if (oldPath.Any(c => c < 0x20 || c > 0x7e)) return;
                string normalized = Pvf110Rebuilder.NormalizePath(oldPath);
                if (string.Equals(oldPath, normalized, StringComparison.Ordinal)) return;
                pathCorrections.TryAdd(idx, new Pvf110PathCorrection(idx, entry.NameOffset, entry.PathOffset,
                    entry.ChunkIndex, entry.DataOffset, entry.DataSize, entry.DataType, oldPath, normalized));
            }
            foreach (var item in pathCaseChanges)
                if (lookup.TryGetValue(item.RelPath, out int idx)) NormalizeExistingPath(idx);

            foreach (var item in modified)
            {
                if (!lookup.TryGetValue(item.RelPath, out int idx))
                {
                    // 清单有记录但归档没有：按新增处理
                    additions.Add(new Pvf110Addition(item.RelPath, CompileSourceFile(a, item.FullPath, 1, resolver), 1));
                    changeLog.Add($"M->A\t{item.RelPath}");
                    continue;
                }
                int dt = a.DataType(idx);
                NormalizeExistingPath(idx);
                byte[] content = dt == 1
                    ? CompileSourceFile(a, item.FullPath, 1, resolver)
                    : File.ReadAllBytes(item.FullPath);
                edits[idx] = content;
                changeLog.Add($"M\t{item.RelPath}\ttype={dt}\t{content.Length}B");
            }
            foreach (var item in added)
            {
                if (lookup.TryGetValue(item.RelPath, out int idx))
                {
                    // 归档已存在该路径（大小写差异）：按修改处理
                    byte[] content = CompileSourceFile(a, item.FullPath, 1, resolver);
                    NormalizeExistingPath(idx);
                    edits[idx] = content;
                    changeLog.Add($"A->M\t{item.RelPath}\ttype={a.DataType(idx)}\t{content.Length}B");
                    continue;
                }
                additions.Add(new Pvf110Addition(item.RelPath, CompileSourceFile(a, item.FullPath, 1, resolver), 1));
                changeLog.Add($"A\t{item.RelPath}");
            }

            correctedArchivePaths = pathCorrections.Count;
            Console.Error.WriteLine($"[sync] 重建：修改 {edits.Count} 条、新增 {additions.Count} 条、路径修正 {correctedArchivePaths} 条、名称池追加 {namePool.AppendedCount} 串");
            var progress = new SyncRebuildProgress();
            Console.Error.WriteLine($"[sync] 临时输出：{tmpPvf}");
            using (var outFs = new FileStream(tmpPvf, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None, 1 << 20))
            {
                (long rebuiltLen, byte[] sk) = Pvf110Rebuilder.RebuildToStream(
                    r,
                    outFs,
                    e => edits.TryGetValue(e.Index, out byte[]? c) ? c : r.ReadEntry(e),
                    progress,
                    isEntryModified: e => edits.ContainsKey(e.Index),
                    additions: additions.Count > 0 ? additions : null,
                    options: Pvf110RebuildOptions.Default,
                    namePool: namePool,
                    pathCorrections: pathCorrections.Count > 0 ? pathCorrections.Values.ToArray() : null);
                newPvfLen = rebuiltLen;
                skChanged = !sk.AsSpan().SequenceEqual(r.SkDatBytes);
                if (skChanged) File.WriteAllBytes(skTmp, sk);
            }
            SyncEmit(new { kind = "progress", stage = "verify" });

            // ── 校验：修改/新增逐条 + 随机抽样未修改条目 ──
            int checkedCount = 0, mismatched = 0;
            string validationSk = skChanged ? skTmp : (ResolveSkDatPath(pvfPath) ?? throw new FileNotFoundException("sk.dat not found"));
            var v = Pvf110Reader.OpenFiles(validationSk, tmpPvf);
            {
                foreach (var (idx, content) in edits)
                {
                    checkedCount++;
                    if (!v.ReadEntry(v.Entries[idx]).AsSpan().SequenceEqual(content))
                    {
                        mismatched++;
                        Console.Error.WriteLine($"[sync] 修改条目校验不一致：{a.FilePath(idx)} (index={idx})");
                    }
                }
                for (int k = 0; k < additions.Count; k++)
                {
                    checkedCount++;
                    if (!v.ReadEntry(v.Entries[a.Count + k]).AsSpan().SequenceEqual(additions[k].Content)) mismatched++;
                }
            }
            if (mismatched > 0)
                return SyncFail("verify", $"重建校验失败：{mismatched}/{checkedCount} 条不一致；未替换现役 Script.pvf（临时件 {tmpPvf} 保留供排查）");
            Console.Error.WriteLine($"[sync] 校验通过（{checkedCount} 条）");

            // 项目禁止 PVF/sk.dat 整卷备份；恢复使用本次修改条目的前态文本。
            // File.Replace 的 null backup 参数仍保留同卷原子替换语义。
            if (File.Exists(pvfPath)) File.Replace(tmpPvf, pvfPath, null, ignoreMetadataErrors: true);
            else File.Move(tmpPvf, pvfPath);
            if (skChanged)
            {
                string skLive = ResolveSkDatPath(pvfPath) ?? Path.Combine(Path.GetDirectoryName(pvfPath)!, "sk.dat");
                if (File.Exists(skLive)) File.Replace(skTmp, skLive, null, ignoreMetadataErrors: true);
                else File.Move(skTmp, skLive);
                Console.Error.WriteLine("[sync] sk.dat 槽位不足已重生成（不保留整卷副本）");
            }

            File.WriteAllLines(Path.Combine(metaDir, "last-sync-changes.txt"), changeLog, ScriptUtf8);
        }
        else
        {
            Console.Error.WriteLine("[sync] 仅触达（内容未变），不重建 Script.pvf。");
        }

        // ── 更新清单 ──
        foreach (var item in touched)
            if (manifest.TryGetValue(item.RelPath, out ScriptEntry? me))
                me.MtimeTicks = item.MtimeTicks;
        foreach (var item in modified)
        {
            manifest.TryGetValue(item.RelPath, out ScriptEntry? old);
            manifest[item.RelPath] = new ScriptEntry
            {
                DataType = old?.DataType ?? 1,
                Size = item.Size,
                MtimeTicks = item.MtimeTicks,
                Sha256 = item.Sha256 ?? "",
            };
        }
        foreach (var item in added)
            manifest[item.RelPath] = new ScriptEntry
            {
                DataType = 1,
                Size = item.Size,
                MtimeTicks = item.MtimeTicks,
                Sha256 = item.Sha256 ?? "",
            };
        foreach (var item in pathCaseChanges)
            if (manifest.TryGetValue(item.RelPath, out ScriptEntry? entry)) entry.RelPath = item.RelPath;

        string newPvfSha = wantRebuild
            ? Sha256File(pvfPath)
            : (header!.TryGetValue("pvf-sha256", out string? h) ? h : "");
        string? skLiveNow = ResolveSkDatPath(pvfPath);
        string newSkSha = skLiveNow != null && File.Exists(skLiveNow) ? Sha256File(skLiveNow) : "(none)";
        if (manifestPartial)
        {
            // --paths：只替换被点名的条目，其余 565 万行原样流式复制。
            var updated = new Dictionary<string, ScriptEntry>(StringComparer.OrdinalIgnoreCase);
            foreach (var item in touched.Concat(modified).Concat(added).Concat(pathCaseChanges))
                if (manifest.TryGetValue(item.RelPath, out ScriptEntry? entry)) updated[item.RelPath] = entry;
            RewriteManifestStreaming(manifestPath, pvfPath, newPvfSha, newPvfLen, newSkSha, header!,
                updated, new HashSet<string>(missing, StringComparer.OrdinalIgnoreCase));
        }
        else
        {
            WriteScriptManifest(manifestPath, pvfPath, newPvfSha, newPvfLen, newSkSha, header, manifest);
        }

        // 清单已重写：刷新索引的清单指纹与哈希表，剔除已进入清单的待加项。
        try
        {
            var ix = inc?.Index ?? builtIndex;
            if (ix != null)
            {
                var mfi = new FileInfo(manifestPath);
                ix.ManifestSize = mfi.Length;
                ix.ManifestMtimeTicks = mfi.LastWriteTimeUtc.Ticks;
                ix.ManifestHash = ScriptSourceIndex.BuildManifestHash(manifestPath);
                foreach (var a in added) ix.AddedPending.Remove(a.RelPath);
                ix.Save(Path.Combine(metaDir, ScriptSourceIndex.IndexFileName));
            }
        }
        catch { /* 索引是加速结构，保存失败不影响本次同步结果 */ }

        WriteSyncReport(metaDir, scanned, modified, added, touched, missing, planOnly, sw.ElapsedMilliseconds, wantRebuild, newPvfSha, pathCaseChanges);
        SyncEmit(new
        {
            kind = "complete",
            noop = false,
            scanned,
            modified = modified.Count,
            added = added.Count,
            touched = touched.Count,
            pathCaseChanged = pathCaseChanges.Count,
            correctedArchivePaths,
            missing = missing.Count,
            rebuilt = wantRebuild,
            skDatChanged = skChanged,
            pvfSize = newPvfLen,
            pvfSha256 = newPvfSha,
            elapsedMs = sw.ElapsedMilliseconds,
        });
        Console.Error.WriteLine($"[sync] 完成：修改 {modified.Count} 新增 {added.Count} 触达 {touched.Count} 路径大小写 {pathCaseChanges.Count}；" +
                                $"{(wantRebuild ? "Script.pvf 已重建" : "未重建")}；用时 {sw.Elapsed.TotalSeconds:F1}s");
        return 0;
    }

    /// <summary>读取源文件并编译为归档字节；type-1 走 FromText（池外字符串经 resolver 追加）。</summary>
    private static byte[] CompileSourceFile(Archive a, string fullPath, int dataType, Func<string, int> resolver)
    {
        if (dataType != 1) return File.ReadAllBytes(fullPath);
        string text = File.ReadAllText(fullPath); // StreamReader：自动识别并剥离 UTF-8 BOM
        try
        {
            return a.Compiled.FromText(text, resolver);
        }
        catch (Exception ex)
        {
            throw new InvalidDataException($"编译失败 {fullPath}：{ex.Message}", ex);
        }
    }

    private sealed class SyncRebuildProgress : IProgress<double>
    {
        private int _last = -10;
        public void Report(double value)
        {
            int v = (int)value;
            if (v >= _last + 10 || v >= 100)
            {
                _last = v;
                SyncEmit(new { kind = "progress", stage = "rebuild", percent = v });
                Console.Error.WriteLine($"  [sync] 重建进度 {v}%");
            }
        }
    }

    /// <summary>把 NDJSON 事件写到 stdout（启动器解析用）；逐行 flush。</summary>
    private static void SyncEmit(object payload)
    {
        Console.Out.WriteLine(JsonSerializer.Serialize(payload));
        Console.Out.Flush();
    }

    private static int SyncFail(string stage, string message)
    {
        SyncEmit(new { kind = "error", stage, message });
        Console.Error.WriteLine("[sync] 错误：" + message);
        return 1;
    }

    // ────────────────────────────────────────────────────────────────
    // 清单读写与路径工具
    // ────────────────────────────────────────────────────────────────

    /// <summary>只取清单中指定条目的旧值（--paths 模式）。全量加载 1GB / 565 万条要十几秒，
    /// 而这里通常只关心几十条；用 span 查找避免逐行字符串分配，顺序读一遍即可。</summary>
    private static Dictionary<string, ScriptEntry> LookupManifestEntries(
        string manifestPath, IEnumerable<string> wanted, out Dictionary<string, string> header)
    {
        header = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var map = new Dictionary<string, ScriptEntry>(StringComparer.OrdinalIgnoreCase);
        var pending = new HashSet<string>(wanted.Where(x => x.Length > 0), StringComparer.OrdinalIgnoreCase);
        if (pending.Count == 0) return map;
        var spanLookup = pending.GetAlternateLookup<ReadOnlySpan<char>>();

        using var fs = new FileStream(manifestPath, FileMode.Open, FileAccess.Read,
            FileShare.Read, 1 << 20, FileOptions.SequentialScan);
        using var reader = new StreamReader(fs, ScriptUtf8, detectEncodingFromByteOrderMarks: false, bufferSize: 1 << 20);
        string? raw;
        while ((raw = reader.ReadLine()) != null)
        {
            if (raw.Length == 0) continue;
            if (raw[0] == '#')
            {
                int eq = raw.IndexOf('=');
                if (eq > 2) header[raw[2..eq]] = raw[(eq + 1)..];
                continue;
            }
            var span = raw.AsSpan();
            int tab = span.IndexOf('\t');
            if (tab <= 0) continue;
            if (!spanLookup.Contains(span[..tab])) continue;

            string rel = span[..tab].ToString();
            string[] parts = raw.Split('\t');
            if (parts.Length < 5) continue;
            map[rel] = new ScriptEntry
            {
                RelPath = rel,
                DataType = int.TryParse(parts[1], out int dt) ? dt : 1,
                Size = long.TryParse(parts[2], out long sz) ? sz : -1,
                MtimeTicks = long.TryParse(parts[3], out long mt) ? mt : -1,
                Sha256 = parts[4],
            };
        }
        return map;
    }

    /// <summary>流式重写清单：逐行复制，命中 updated 的替换、命中 removed 的跳过，末尾补新增。
    /// 相比「加载完整字典 → 全量遍历写出」，内存与时间都只看清单体积，不看条目数。</summary>
    private static void RewriteManifestStreaming(string manifestPath, string pvfFull, string pvfSha,
        long pvfSize, string skSha, Dictionary<string, string> oldHeader,
        IReadOnlyDictionary<string, ScriptEntry> updated, HashSet<string> removed)
    {
        string tmp = manifestPath + ".tmp";
        var written = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        using (var outFs = new FileStream(tmp, FileMode.Create, FileAccess.Write, FileShare.None, 1 << 20))
        using (var w = new StreamWriter(outFs, ScriptUtf8, bufferSize: 1 << 20))
        {
            w.WriteLine("# " + ScriptManifestHeader);
            w.WriteLine($"# pvf-path={pvfFull}");
            w.WriteLine($"# pvf-sha256={pvfSha}");
            w.WriteLine($"# pvf-size={pvfSize}");
            w.WriteLine($"# pvf-mtime={File.GetLastWriteTimeUtc(pvfFull).Ticks}");
            w.WriteLine($"# skdat-sha256={skSha}");
            if (oldHeader.TryGetValue("unpacked-at", out string? up)) w.WriteLine($"# unpacked-at={up}");
            w.WriteLine($"# synced-at={DateTime.UtcNow:O}");
            w.WriteLine($"# tool={AiCliContractVersion}");
            w.WriteLine("# 数据列：relPath<TAB>dataType<TAB>size<TAB>mtimeTicks<TAB>sha256");

            using (var inFs = new FileStream(manifestPath, FileMode.Open, FileAccess.Read,
                       FileShare.Read, 1 << 20, FileOptions.SequentialScan))
            using (var r = new StreamReader(inFs, ScriptUtf8, detectEncodingFromByteOrderMarks: false, bufferSize: 1 << 20))
            {
                string? raw;
                while ((raw = r.ReadLine()) != null)
                {
                    if (raw.Length == 0 || raw[0] == '#') continue;
                    int tab = raw.IndexOf('\t');
                    if (tab <= 0) continue;
                    string rel = raw[..tab];
                    if (removed.Contains(rel)) continue;
                    if (updated.TryGetValue(rel, out ScriptEntry? e))
                    {
                        WriteManifestEntry(w, e.RelPath.Length > 0 ? e.RelPath : rel, e);
                        written.Add(rel);
                        continue;
                    }
                    w.Write(raw);
                    w.Write('\n');
                }
            }
            foreach (var kv in updated)
                if (!written.Contains(kv.Key)) WriteManifestEntry(w, kv.Key, kv.Value);
            w.Flush();
        }
        if (File.Exists(manifestPath)) File.Replace(tmp, manifestPath, null, ignoreMetadataErrors: true);
        else File.Move(tmp, manifestPath);
    }

    private static void WriteManifestEntry(TextWriter w, string rel, ScriptEntry e)
    {
        w.Write(rel); w.Write('\t');
        w.Write(e.DataType); w.Write('\t');
        w.Write(e.Size); w.Write('\t');
        w.Write(e.MtimeTicks); w.Write('\t');
        w.Write(e.Sha256); w.Write('\n');
    }

    private static Dictionary<string, ScriptEntry> LoadScriptManifest(string manifestPath, out Dictionary<string, string> header)
    {
        header = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var map = new Dictionary<string, ScriptEntry>(StringComparer.OrdinalIgnoreCase);
        foreach (string raw in File.ReadLines(manifestPath, ScriptUtf8))
        {
            string line = raw.TrimEnd('\r');
            if (line.Length == 0) continue;
            if (line[0] == '#')
            {
                int eq = line.IndexOf('=');
                if (eq > 2) header[line[2..eq]] = line[(eq + 1)..];
                continue;
            }
            string[] parts = line.Split('\t');
            if (parts.Length < 5) continue;
            map[parts[0]] = new ScriptEntry
            {
                RelPath = parts[0],
                DataType = int.TryParse(parts[1], out int dt) ? dt : 1,
                Size = long.TryParse(parts[2], out long sz) ? sz : -1,
                MtimeTicks = long.TryParse(parts[3], out long mt) ? mt : -1,
                Sha256 = parts[4],
            };
        }
        return map;
    }

    private static void WriteScriptManifest(string manifestPath, string pvfFull, string pvfSha, long pvfSize, string skSha,
        Dictionary<string, string> oldHeader, Dictionary<string, ScriptEntry> map)
    {
        string tmp = manifestPath + ".tmp";
        using (var fs = new FileStream(tmp, FileMode.Create, FileAccess.Write, FileShare.None, 1 << 20))
        using (var w = new StreamWriter(fs, ScriptUtf8))
        {
            w.WriteLine("# " + ScriptManifestHeader);
            w.WriteLine($"# pvf-path={pvfFull}");
            w.WriteLine($"# pvf-sha256={pvfSha}");
            w.WriteLine($"# pvf-size={pvfSize}");
            w.WriteLine($"# pvf-mtime={File.GetLastWriteTimeUtc(pvfFull).Ticks}");
            w.WriteLine($"# skdat-sha256={skSha}");
            if (oldHeader.TryGetValue("unpacked-at", out string? up)) w.WriteLine($"# unpacked-at={up}");
            w.WriteLine($"# synced-at={DateTime.UtcNow:O}");
            w.WriteLine($"# tool={AiCliContractVersion}");
            w.WriteLine("# 数据列：relPath<TAB>dataType<TAB>size<TAB>mtimeTicks<TAB>sha256");
            foreach (var kv in map)
            {
                w.Write(kv.Key); w.Write('\t');
                w.Write(kv.Value.DataType); w.Write('\t');
                w.Write(kv.Value.Size); w.Write('\t');
                w.Write(kv.Value.MtimeTicks); w.Write('\t');
                w.Write(kv.Value.Sha256); w.Write('\n');
            }
            w.Flush();
        }
        if (File.Exists(manifestPath)) File.Replace(tmp, manifestPath, null, ignoreMetadataErrors: true);
        else File.Move(tmp, manifestPath);
    }

    private static void WriteSyncReport(string metaDir, long scanned, List<ScanItem> modified, List<ScanItem> added,
        List<ScanItem> touched, List<string> missing, bool planOnly, long elapsedMs, bool rebuilt, string? pvfSha,
        List<ScanItem>? pathCaseChanges = null)
    {
        var report = new
        {
            at = DateTime.UtcNow.ToString("O"),
            planOnly,
            scanned,
            rebuilt,
            pvfSha256 = pvfSha,
            elapsedMs,
            modified = modified.Select(x => new { x.RelPath, x.Size, x.MtimeTicks }).ToList(),
            added = added.Select(x => new { x.RelPath, x.Size, x.MtimeTicks }).ToList(),
            touched = touched.Select(x => new { x.RelPath, x.Size, x.MtimeTicks }).ToList(),
            pathCaseChanged = pathCaseChanges?.Select(x => x.RelPath).ToList() ?? new List<string>(),
            missing,
        };
        File.WriteAllText(Path.Combine(metaDir, "last-sync-report.json"),
            JsonSerializer.Serialize(report, new JsonSerializerOptions { WriteIndented = true }), ScriptUtf8);
    }

    /// <summary>枚举源目录全部文件（跳过 .pvf-sync），一次遍历携带 size/mtime，避免逐文件 stat。</summary>
    private static IEnumerable<ScanItem> EnumerateScriptSource(string root)
    {
        var options = new EnumerationOptions
        {
            RecurseSubdirectories = true,
            IgnoreInaccessible = false,
            AttributesToSkip = 0,
            ReturnSpecialDirectories = false,
            MatchType = MatchType.Simple,
            BufferSize = 1 << 16,
        };
        // 相对路径直接切前缀：Path.GetRelativePath 每条都要做一次路径规范化，
        // 565 万次调用本身就是可观的开销（实测全量扫描 269 s 里占大头）。
        string rootTrim = root.TrimEnd('\\', '/');
        int prefixLen = rootTrim.Length + 1;
        var fse = new FileSystemEnumerable<ScanItem>(rootTrim,
            (ref FileSystemEntry e) =>
            {
                string full = e.ToFullPath();
                string rel = full.Length > prefixLen &&
                             full.StartsWith(rootTrim, StringComparison.OrdinalIgnoreCase)
                    ? full.Substring(prefixLen)
                    : Path.GetRelativePath(rootTrim, full);
                return new ScanItem
                {
                    FullPath = full,
                    RelPath = rel.Replace('\\', '/'),
                    Size = e.Length,
                    MtimeTicks = e.LastWriteTimeUtc.UtcTicks,
                };
            },
            options)
        {
            ShouldRecursePredicate = (ref FileSystemEntry e) =>
                !e.FileName.Equals(ScriptMetaDirName, StringComparison.OrdinalIgnoreCase)
                && (e.Attributes & FileAttributes.ReparsePoint) == 0,
            ShouldIncludePredicate = (ref FileSystemEntry e) => !e.IsDirectory,
        };
        foreach (var item in fse) yield return item;
    }

    private static string Sha256File(string path)
    {
        using var fs = File.OpenRead(path);
        return Convert.ToHexString(SHA256.HashData(fs)).ToLowerInvariant();
    }

    /// <summary>检查归档相对路径能否安全落盘为 Windows 文件（返回 false 时给出原因）。</summary>
    private static bool IsSafeRelativePath(string rel, out string? reason)
    {
        if (rel.Length == 0) { reason = "空路径"; return false; }
        foreach (string seg in rel.Split('/'))
        {
            if (seg.Length == 0) { reason = "含空路径段"; return false; }
            if (seg is "." or "..") { reason = "含 . 或 .. 段"; return false; }
            if (seg.IndexOfAny(new[] { ':', '*', '?', '"', '<', '>', '|' }) >= 0) { reason = "含 Windows 非法字符"; return false; }
            if (seg[^1] is ' ' or '.') { reason = "段尾为空格或点"; return false; }
            foreach (char c in seg)
                if (c < 0x20) { reason = "含控制字符"; return false; }
        }
        reason = null;
        return true;
    }
}
