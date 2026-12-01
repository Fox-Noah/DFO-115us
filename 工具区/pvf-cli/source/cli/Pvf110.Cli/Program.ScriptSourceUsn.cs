// sync-script 的 USN 增量路径：有效索引 + 日志增量 → 与全量扫描等价的
// added/modified/touched/missing 分类。任何一步不可用都返回 null，
// 调用方退回原全量路径——正确性优先于速度。
//
// 目录改名的特别处理：子文件不会各拿一条日志记录，需要枚举改名后
// 子树，用「旧根+子路径」还原旧 relpath 记 missing、「新根+子路径」
// 记 added——这与全量扫描对同一事件的判定逐条一致。改名后子树的文件
// 若在同窗口内另有自己的记录（写入/删除），顺序处理保证用最新路径
// 解析；同一路径按 relpath 去重，旧位置分类会被撤销重判。
using System.IO.Enumeration;
using System.Security.Cryptography;
using System.Text;

namespace Pvf110.Cli;

internal static partial class Program
{
    /// <summary>增量扫描的产出，字段与全量扫描的四张清单一一对应。</summary>
    private sealed class IncrementalScan
    {
        public long Scanned;
        public List<ScanItem> Modified = new();
        public List<ScanItem> Added = new();
        public List<ScanItem> Touched = new();
        public List<string> Missing = new();
        public ScriptSourceIndex Index = new();
        public long EndUsn;
        /// <summary>增量窗口内有任何相关记录（索引结构变了 → 需要整存，不能只改水位）。</summary>
        public bool Dirty;
        /// <summary>窗口内读到的记录总数与落到脚本树内的数量（诊断记录解析是否失效）。</summary>
        public int RecordsSeen;
        public int RecordsUnderTree;
    }

    /// <summary>清单按需查询：bootstrap 用内存 dict，增量路径用索引哈希+行读。</summary>
    private delegate bool ManifestLookup(string rel,
        out long size, out long mtime, out string sha);

    /// <summary>对一组 USN 记录应用分类。manifest 查询由调用方注入。
    /// NeedFull=true 表示遇到无法确定的形态，调用方必须退回全量。</summary>
    private sealed class IncrementalClassifier
    {
        private readonly ScriptSourceIndex _ix;
        private readonly ManifestLookup _lookup;
        private readonly string _scriptDir;
        private readonly Dictionary<string, ScanItem> _modified = new(StringComparer.OrdinalIgnoreCase);
        private readonly Dictionary<string, ScanItem> _added = new(StringComparer.OrdinalIgnoreCase);
        private readonly Dictionary<string, ScanItem> _touched = new(StringComparer.OrdinalIgnoreCase);
        private readonly HashSet<string> _liveRel = new(StringComparer.OrdinalIgnoreCase);
        private readonly Dictionary<ulong, string> _dirOldPaths = new();
        private readonly List<(string oldFull, string newFull)> _dirRenames = new();
        private long _fileDelta;
        private bool _needFull;
        private bool _dirty;
        private int _underTree;

        internal IncrementalClassifier(ScriptSourceIndex ix, ManifestLookup lookup, string scriptDir)
        {
            _ix = ix;
            _lookup = lookup;
            _scriptDir = scriptDir;
        }

        internal bool NeedFull => _needFull;
        internal bool Dirty => _dirty;
        internal int UnderTree => _underTree;
        internal ICollection<ScanItem> Modified => _modified.Values;
        internal ICollection<ScanItem> Added => _added.Values;
        internal ICollection<ScanItem> Touched => _touched.Values;
        /// <summary>本窗口内被任何方式触及过的 relpath（活动侧+消亡侧+改名两侧），
        /// bootstrap 合并全量清单时以它为准做替换。</summary>
        internal readonly HashSet<string> DeltaRels = new(StringComparer.OrdinalIgnoreCase);
        internal long FileDelta => _fileDelta;

        internal bool Apply(UsnJournal.UsnChange c)
        {
            _dirty = true;
            if (c.IsDirectory)
                ApplyDir(c);
            else
                ApplyFile(c);
            return !_needFull;
        }

        private string? UnderTreeFullPath(ulong parentFrn, string name)
        {
            string? dir = _ix.DirPathOf(parentFrn);
            if (dir is null) return null;
            return dir + "\\" + name;
        }

        private string ToRel(string fullPath)
        {
            return fullPath.Substring(_scriptDir.Length + 1).Replace('\\', '/');
        }

        private void ApplyDir(UsnJournal.UsnChange c)
        {
            // .pvf-sync 与 reparse 目录不进入表：其子项自然解析失败而被排除，
            // 与全量枚举器的 ShouldRecursePredicate 判定一致。
            bool excluded =
                (c.Attributes & 0x00000400) != 0 ||
                (c.ParentFrn == _ix.RootFrn &&
                 string.Equals(c.Name, ScriptMetaDirName, StringComparison.OrdinalIgnoreCase));

            if ((c.Reason & UsnJournal.ReasonDelete) != 0)
            {
                if (_ix.Dirs.TryGetValue(c.Frn, out var node)) node.Gone = true;
                return;
            }
            if ((c.Reason & UsnJournal.ReasonRenameOld) != 0)
            {
                string? oldPath = _ix.DirPathOf(c.Frn);
                _dirOldPaths[c.Frn] = oldPath ?? "";
                return;
            }
            if (excluded)
            {
                _ix.Dirs.Remove(c.Frn);
                return;
            }
            if ((c.Reason & (UsnJournal.ReasonCreate | UsnJournal.ReasonRenameNew)) != 0)
            {
                _ix.Dirs[c.Frn] = new ScriptSourceIndex.DirNode { ParentFrn = c.ParentFrn, Name = c.Name };
                if ((c.Reason & UsnJournal.ReasonRenameNew) != 0)
                {
                    string? newPath = _ix.DirPathOf(c.Frn);
                    _dirOldPaths.TryGetValue(c.Frn, out string? oldPath);
                    _dirOldPaths.Remove(c.Frn);
                    _dirRenames.Add((oldPath ?? "", newPath ?? ""));
                }
            }
        }

        private void ApplyFile(UsnJournal.UsnChange c)
        {
            if ((c.Reason & (UsnJournal.ReasonDelete | UsnJournal.ReasonRenameOld)) != 0)
            {
                string? full = UnderTreeFullPath(c.ParentFrn, c.Name);
                if (full is null) return; // 从来不在脚本树内
                _underTree++;
                string rel = ToRel(full);
                DeltaRels.Add(rel);
                _liveRel.Remove(rel);
                RevokeClassified(rel);
                if (!_ix.AddedPending.Remove(rel))
                {
                    if (_lookup(rel, out long size, out long mt, out string sha))
                    {
                        _ix.Orphans[rel] = new ScriptSourceIndex.Orphan
                        { RelPath = rel, Size = size, MtimeTicks = mt, Sha256 = sha };
                    }
                }
                _fileDelta--;
                return;
            }
            // 活动侧：同一路径多次记录只处理一次（写+关+改属性是常态）；
            // 目录改名枚举出的文件也可能与自己的记录撞车，去重按 relpath。
            string? path = UnderTreeFullPath(c.ParentFrn, c.Name);
            if (path is null) return;
            _underTree++;
            string live = ToRel(path);
            if (!_liveRel.Add(live)) return;
            DeltaRels.Add(live);
            _fileDelta += ((c.Reason & (UsnJournal.ReasonCreate | UsnJournal.ReasonRenameNew)) != 0) ? 1 : 0;
            ClassifyLive(path, live);
        }

        private void RevokeClassified(string rel)
        {
            _added.Remove(rel);
            _modified.Remove(rel);
            _touched.Remove(rel);
        }

        /// <summary>对存在着的文件做清单比对分类（stat+按需 sha256）。</summary>
        private void ClassifyLive(string fullPath, string rel)
        {
            FileInfo fi;
            try { fi = new FileInfo(fullPath); }
            catch { return; }
            var item = new ScanItem { FullPath = fullPath, RelPath = rel, Size = fi.Length, MtimeTicks = fi.LastWriteTimeUtc.Ticks };
            RevokeClassified(rel);
            if (!_lookup(rel, out long size, out long mt, out string sha))
            {
                _added[rel] = item;
                _ix.AddedPending.Add(rel);
                _ix.Orphans.Remove(rel);
                return;
            }
            _ix.Orphans.Remove(rel);
            _ix.AddedPending.Remove(rel);
            if (item.Size == size && item.MtimeTicks == mt) return; // 未动过
            try
            {
                item.Sha256 = Sha256File(fullPath);
            }
            catch { _needFull = true; return; }
            if (item.Sha256 == sha) _touched[rel] = item;
            else _modified[rel] = item;
        }

        /// <summary>目录改名的子树迁移：枚举新位置，逐文件映射旧路径。</summary>
        internal void FinishDirRenames()
        {
            foreach (var (oldFull, newFull) in _dirRenames)
            {
                bool oldUnder = oldFull.Length > 0;
                if (newFull.Length == 0 || !Directory.Exists(newFull))
                {
                    // 改名出树或随即删除：子文件旧路径无法逐一还原——退回全量。
                    if (oldUnder) _needFull = true;
                    continue;
                }
                string newRoot;
                try { newRoot = Path.GetFullPath(newFull); } catch { _needFull = true; continue; }
                IEnumerable<string> files;
                try
                {
                    files = Directory.EnumerateFiles(newRoot, "*",
                        new EnumerationOptions { RecurseSubdirectories = true, AttributesToSkip = 0 });
                }
                catch { _needFull = true; continue; }
                foreach (var f in files)
                {
                    string suffix = Path.GetRelativePath(newRoot, f).Replace('\\', '/');
                    if (oldUnder)
                    {
                        string oldRel = ToRel(oldFull) + "/" + suffix;
                        DeltaRels.Add(oldRel);
                        _liveRel.Remove(oldRel);
                        RevokeClassified(oldRel);
                        if (!_ix.AddedPending.Remove(oldRel))
                        {
                            if (_lookup(oldRel, out long size, out long mt, out string sha))
                            {
                                _ix.Orphans[oldRel] = new ScriptSourceIndex.Orphan
                                { RelPath = oldRel, Size = size, MtimeTicks = mt, Sha256 = sha };
                            }
                        }
                        _fileDelta--;
                    }
                    string newRel = ToRel(newRoot) + "/" + suffix;
                    DeltaRels.Add(newRel);
                    if (!_liveRel.Add(newRel)) continue;
                    _fileDelta++; // 树内改名时与上面的 -- 相抵为 0
                    ClassifyLive(f, newRel);
                    if (_needFull) return;
                }
            }
            _dirRenames.Clear();
            // 只剩旧侧没有新侧的目录改名（新记录未到或不属本窗口）：无法确定去向，退回全量。
            foreach (var old in _dirOldPaths.Values)
                if (old.Length > 0) { _needFull = true; return; }
            _dirOldPaths.Clear();
        }
    }

    /// <summary>把目录规范成「绝对路径 + 无尾分隔符」，用于跨调用方比较与下游路径拼接。
    /// 相对路径按当前工作目录解析（启动器以客户端根为 cwd 调 "script"）。</summary>
    private static string CanonicalDir(string dir)
    {
        if (string.IsNullOrWhiteSpace(dir)) return "";
        string full;
        try { full = Path.GetFullPath(dir); } catch { full = dir; }
        string trimmed = full.TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar);
        return trimmed.EndsWith(":", StringComparison.Ordinal)
            ? trimmed + Path.DirectorySeparatorChar
            : trimmed;
    }

    /// <summary>尝试走 USN 增量；不可行（任一校验失败）返回 null，
    /// failReason 记录失败环节供排查（不影响静默回退语义）。</summary>
    private static IncrementalScan? SyncScriptIncremental(
        string scriptDir, string metaDir, string manifestPath, out string? failReason)
    {
        failReason = null;
        // 调用方传什么形式都得能命中索引：相对路径（启动器传 "script"）、带尾斜杠、
        // 大小写不同（盘符/目录名）、短路径——对外发布时不能要求使用者做路径对齐，
        // 否则对方一次「脚本目录字符串不一样」就静默退回 3 分钟全量扫描。
        scriptDir = CanonicalDir(scriptDir);
        metaDir = CanonicalDir(metaDir);
        manifestPath = Path.GetFullPath(manifestPath);

        string? root = UsnJournal.VolumeRootOf(scriptDir);
        if (root is null) { failReason = "volume-root"; return null; }
        using var volume = UsnJournal.OpenVolume(root);
        if (volume is null) { failReason = "open-volume"; return null; }
        var info = UsnJournal.QueryJournal(volume);
        if (info is null) { failReason = "query-journal"; return null; }

        string indexPath = Path.Combine(metaDir, ScriptSourceIndex.IndexFileName);
        var ix = ScriptSourceIndex.Load(indexPath);
        if (ix is null) { failReason = "index-load"; return null; }
        if (!string.Equals(CanonicalDir(ix.ScriptDir), scriptDir, StringComparison.OrdinalIgnoreCase))
        {
            failReason = $"script-dir（索引={ix.ScriptDir} 传入={scriptDir}）";
            return null;
        }
        if (ix.JournalId != info.JournalId) { failReason = "journal-id"; return null; }
        // 回卷判断必须用 FirstUsn：LowestValidUsn 在多数卷上恒为 0，用它等于永不判回卷，
        // 于是直接去读已被回收的区间 → 内核拒绝 → 只能退回全量（2026-10-18 实测）。
        long lowestUsn = Math.Max(info.LowestValidUsn, info.FirstUsn);
        if (ix.LastUsn < lowestUsn)
        {
            failReason = $"journal-wrapped（水位 {ix.LastUsn} < 日志起点 {lowestUsn}，跨度 {(info.NextUsn - lowestUsn) >> 20}MB）";
            return null;
        }
        if (ix.LastUsn > info.NextUsn) { failReason = "usn-future"; return null; }
        var mf = new FileInfo(manifestPath);
        if (!mf.Exists || mf.Length != ix.ManifestSize ||
            mf.LastWriteTimeUtc.Ticks != ix.ManifestMtimeTicks) { failReason = "manifest-fingerprint"; return null; }

        // 清单句柄全程开着做随机行读，比每条记录开关文件快一个数量级。
        using var manifestFs = new FileStream(manifestPath, FileMode.Open, FileAccess.Read,
            FileShare.Read, 1 << 16, FileOptions.RandomAccess);
        var lookup = new ManifestLookup((string rel, out long size, out long mt, out string sha) =>
        {
            size = 0; mt = 0; sha = "";
            if (!ix.TryManifestLine(manifestFs, rel, out string? line, out _)) return false;
            var e = ScriptSourceIndex.ParseManifestEntry(line!);
            size = e.size; mt = e.mtime; sha = e.sha;
            return true;
        });
        var cls = new IncrementalClassifier(ix, lookup, scriptDir);
        int records = 0;
        if (!UsnJournal.ReadChanges(volume, info.JournalId, ix.LastUsn,
                UsnJournal.ReasonMaskRelevant, info.NextUsn,
                c => { records++; return cls.Apply(c); }, out long endUsn, out string? readError))
        {
            failReason = cls.NeedFull ? "unresolvable-delta" : ("read-journal " + readError);
            return null;
        }
        // 读取期间日志也可能回卷：确认我们覆盖到的区间仍然有效。
        var after = UsnJournal.QueryJournal(volume);
        if (after is null || after.JournalId != info.JournalId ||
            ix.LastUsn < Math.Max(after.LowestValidUsn, after.FirstUsn))
        { failReason = "journal-wrapped-midread"; return null; }
        cls.FinishDirRenames();
        if (cls.NeedFull) { failReason = "unresolvable-delta"; return null; }

        var missing = new List<string>(ix.Orphans.Count);
        foreach (var o in ix.Orphans.Values) missing.Add(o.RelPath);
        ix.FileCount += cls.FileDelta;
        ix.LastUsn = endUsn;

        return new IncrementalScan
        {
            Scanned = ix.FileCount,
            Modified = new List<ScanItem>(cls.Modified),
            Added = new List<ScanItem>(cls.Added),
            Touched = new List<ScanItem>(cls.Touched),
            Missing = missing,
            Index = ix,
            EndUsn = endUsn,
            Dirty = cls.Dirty,
            RecordsSeen = records,
            RecordsUnderTree = cls.UnderTree,
        };
    }

    /// <summary>
    /// sync-selftest &lt;scriptDir&gt;：对既有 scan-index.bin 做合成日志记录驱动的分类对拍。
    /// 在树内真实做 增/删/改/触达/文件改名/目录改名 一组变动，合成等价 UsnChange 喂给
    /// 增量分类器，结果与全量扫描（EnumerateScriptSource+清单）逐表对比。只验证分类
    /// 管线正确性；journal 读取本身需要提权，不在本命令覆盖范围。
    /// </summary>
    private static int SyncSelfTest(string[] args)
    {
        string? dirArg = args.Length > 1 && !args[1].StartsWith("--", StringComparison.Ordinal) ? args[1] : null;
        if (dirArg is null)
        {
            Console.Error.WriteLine("sync-selftest requires <scriptDir>");
            return 1;
        }
        string scriptDir = Path.GetFullPath(dirArg);
        string metaDir = Path.Combine(scriptDir, ScriptMetaDirName);
        string manifestPath = Path.Combine(metaDir, ScriptManifestFileName);
        string indexPath = Path.Combine(metaDir, ScriptSourceIndex.IndexFileName);
        var ix = ScriptSourceIndex.Load(indexPath);
        if (ix is null)
        {
            Console.Error.WriteLine("[selftest] 无有效索引（先跑 sync-script --plan 建立）");
            return 1;
        }
        if (!string.Equals(ix.ScriptDir, scriptDir, StringComparison.OrdinalIgnoreCase))
        {
            Console.Error.WriteLine($"[selftest] 索引目录不匹配：{ix.ScriptDir} != {scriptDir}");
            return 1;
        }

        var changes = new List<UsnJournal.UsnChange>();
        ulong fakeFrn = 1;
        void Rec(ulong frn, string parentRel, string name, uint reason, bool isDir)
        {
            string parentFull = parentRel.Length == 0 ? scriptDir : Path.Combine(scriptDir, parentRel.Replace('/', '\\'));
            if (!ScriptSourceIndex.TryFileId(parentFull, out ulong pfrn))
                throw new InvalidOperationException("parent frn 解析失败：" + parentFull);
            changes.Add(new UsnJournal.UsnChange
            {
                Frn = frn, ParentFrn = pfrn, Reason = reason, Name = name,
                Attributes = isDir ? UsnJournal.AttrDirectory : 0,
            });
        }
        ulong DirFrnOf(string rel)
        {
            string full = rel.Length == 0 ? scriptDir : Path.Combine(scriptDir, rel.Replace('/', '\\'));
            if (!ScriptSourceIndex.TryFileId(full, out ulong f)) throw new InvalidOperationException("dir frn：" + full);
            return f;
        }

        File.WriteAllText(Path.Combine(scriptDir, "a.txt"), "modified-content");
        Rec(fakeFrn++, "", "a.txt", 0x00000001 | 0x80000000, false); // DATA_OVERWRITE|CLOSE
        File.SetLastWriteTimeUtc(Path.Combine(scriptDir, "b.txt"), DateTime.UtcNow.AddHours(1));
        Rec(fakeFrn++, "", "b.txt", 0x00008000 | 0x80000000, false); // BASIC_INFO|CLOSE
        File.Delete(Path.Combine(scriptDir, "c.txt"));
        Rec(fakeFrn++, "", "c.txt", UsnJournal.ReasonDelete, false);
        File.Move(Path.Combine(scriptDir, "ren.txt"), Path.Combine(scriptDir, "ren2.txt"));
        Rec(fakeFrn, "", "ren.txt", UsnJournal.ReasonRenameOld, false);
        Rec(fakeFrn++, "", "ren2.txt", UsnJournal.ReasonRenameNew, false);
        Directory.Move(Path.Combine(scriptDir, "dirA"), Path.Combine(scriptDir, "dirB"));
        ulong dirFrn = DirFrnOf("dirB");
        Rec(dirFrn, "", "dirA", UsnJournal.ReasonRenameOld, true);
        Rec(dirFrn, "", "dirB", UsnJournal.ReasonRenameNew, true);
        Directory.CreateDirectory(Path.Combine(scriptDir, "newdir"));
        Rec(DirFrnOf("newdir"), "", "newdir", UsnJournal.ReasonCreate, true);
        File.WriteAllText(Path.Combine(scriptDir, "newdir", "newf.txt"), "new");
        Rec(fakeFrn++, "newdir", "newf.txt", UsnJournal.ReasonCreate | 0x80000000, false);

        using var manifestFs = new FileStream(manifestPath, FileMode.Open, FileAccess.Read, FileShare.Read, 1 << 16);
        var lookup = new ManifestLookup((string rel, out long size, out long mt, out string sha) =>
        {
            size = 0; mt = 0; sha = "";
            if (!ix.TryManifestLine(manifestFs, rel, out string? line, out _)) return false;
            var e = ScriptSourceIndex.ParseManifestEntry(line!);
            size = e.size; mt = e.mtime; sha = e.sha;
            return true;
        });
        var cls = new IncrementalClassifier(ix, lookup, scriptDir);
        foreach (var c in changes) cls.Apply(c);
        cls.FinishDirRenames();

        var incModified = cls.Modified.Select(x => x.RelPath).OrderBy(x => x).ToList();
        var incAdded = cls.Added.Select(x => x.RelPath).OrderBy(x => x).ToList();
        var incTouched = cls.Touched.Select(x => x.RelPath).OrderBy(x => x).ToList();
        var incMissing = ix.Orphans.Keys.OrderBy(x => x).ToList();

        var manifest = LoadScriptManifest(manifestPath, out _);
        var expAdded = new List<string>();
        var expModified = new List<string>();
        var expTouched = new List<string>();
        var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        foreach (var item in EnumerateScriptSource(scriptDir))
        {
            seen.Add(item.RelPath);
            if (!manifest.TryGetValue(item.RelPath, out var me)) { expAdded.Add(item.RelPath); continue; }
            if (item.Size == me.Size && item.MtimeTicks == me.MtimeTicks) continue;
            string sha = Sha256File(item.FullPath);
            if (sha == me.Sha256) expTouched.Add(item.RelPath); else expModified.Add(item.RelPath);
        }
        var expMissing = manifest.Keys.Where(k => !seen.Contains(k)).OrderBy(x => x).ToList();
        expAdded.Sort(); expModified.Sort(); expTouched.Sort();

        int fails = 0;
        void Diff(string name, List<string> inc, List<string> exp)
        {
            var onlyInc = inc.Except(exp, StringComparer.OrdinalIgnoreCase).ToList();
            var onlyExp = exp.Except(inc, StringComparer.OrdinalIgnoreCase).ToList();
            if (onlyInc.Count == 0 && onlyExp.Count == 0)
            {
                Console.Error.WriteLine($"[selftest] {name}: OK（{exp.Count} 条）");
                return;
            }
            fails++;
            Console.Error.WriteLine($"[selftest] {name}: 不符；增量多出 {string.Join(",", onlyInc)}；期望多出 {string.Join(",", onlyExp)}");
        }
        Diff("modified", incModified, expModified);
        Diff("added", incAdded, expAdded);
        Diff("touched", incTouched, expTouched);
        Diff("missing", incMissing, expMissing);
        if (cls.NeedFull) { Console.Error.WriteLine("[selftest] 分类器请求退回全量（unresolvable-delta）"); fails++; }
        Console.Error.WriteLine(fails == 0 ? "[selftest] PASS" : $"[selftest] FAIL（{fails} 项）");
        return fails == 0 ? 0 : 1;
    }

    /// <summary>全量路径后建立索引骨架：目录表 + 清单哈希 + 孤儿/待加清单。
    /// 清单哈希在 manifest 重写后重建；孤儿/待加以传入的四张清单为准。</summary>
    private static ScriptSourceIndex? BuildSyncIndex(
        string scriptDir, string metaDir, string manifestPath,
        Dictionary<string, ScriptEntry> manifest,
        List<string> missing, List<ScanItem> addedPending, long fileCount)
    {
        if (!ScriptSourceIndex.TryFileId(scriptDir, out ulong rootFrn)) return null;
        var ix = new ScriptSourceIndex
        {
            ScriptDir = scriptDir,
            RootFrn = rootFrn,
            FileCount = fileCount,
        };
        // 保留已有索引的日志锚点。非提权进程打不开卷句柄（open-volume），全量扫描
        // 之后无法重新锚定；若这里把 JournalId/LastUsn 清成 0，一次非提权运行就会
        // 让之后每次提权启动都因为 "journal-id" 不符而退回全量扫描——实测把
        // 秒级增量永久退化成 4~19 分钟。清单本身已经是本次全量的结果，所以旧水位
        // 只会在下次多读一段日志：分类器按当前磁盘状态核对，多余记录是幂等的。
        var previous = ScriptSourceIndex.Load(Path.Combine(metaDir, ScriptSourceIndex.IndexFileName));
        if (previous != null &&
            string.Equals(previous.ScriptDir, scriptDir, StringComparison.OrdinalIgnoreCase))
        {
            ix.JournalId = previous.JournalId;
            ix.LastUsn = previous.LastUsn;
        }
        // 目录表：与文件枚举器同一个递归/排除口径；父 FRN 用路径缓存避免重复开句柄。
        try
        {
            var options = new EnumerationOptions
            {
                RecurseSubdirectories = true,
                IgnoreInaccessible = false,
                AttributesToSkip = 0,
                ReturnSpecialDirectories = false,
            };
            var frnCache = new Dictionary<string, ulong>(StringComparer.OrdinalIgnoreCase);
            var fse = new FileSystemEnumerable<(string path, string? parent, ulong frn)>(scriptDir,
                (ref FileSystemEntry e) =>
                {
                    ulong frn = 0;
                    ScriptSourceIndex.TryFileId(e.ToFullPath(), out frn);
                    return (e.ToFullPath(), e.Directory.ToString(), frn);
                },
                options)
            {
                ShouldRecursePredicate = (ref FileSystemEntry e) =>
                    !e.FileName.Equals(ScriptMetaDirName, StringComparison.OrdinalIgnoreCase)
                    && (e.Attributes & FileAttributes.ReparsePoint) == 0,
                ShouldIncludePredicate = (ref FileSystemEntry e) => e.IsDirectory,
            };
            foreach (var (path, parent, frn) in fse)
            {
                if (frn == 0 || parent is null) continue;
                if (!frnCache.TryGetValue(parent, out ulong pFrn))
                {
                    if (!ScriptSourceIndex.TryFileId(parent, out pFrn)) continue;
                    frnCache[parent] = pFrn;
                }
                ix.Dirs[frn] = new ScriptSourceIndex.DirNode
                { ParentFrn = pFrn, Name = Path.GetFileName(path) };
            }
        }
        catch { return null; }

        var mf = new FileInfo(manifestPath);
        ix.ManifestSize = mf.Length;
        ix.ManifestMtimeTicks = mf.LastWriteTimeUtc.Ticks;
        foreach (var rel in missing)
            if (manifest.TryGetValue(rel, out var e))
                ix.Orphans[rel] = new ScriptSourceIndex.Orphan
                { RelPath = rel, Size = e.Size, MtimeTicks = e.MtimeTicks, Sha256 = e.Sha256 };
        foreach (var a in addedPending)
            if (!manifest.ContainsKey(a.RelPath))
                ix.AddedPending.Add(a.RelPath);
        return ix;
    }

    /// <summary>bootstrap 后把 anchor→now 的日志增量套在全量结果上：
    /// 全量清单中被增量触及的路径被替换，其余保留。</summary>
    private static void MergeAnchorDelta(
        IncrementalClassifier cls, List<ScanItem> modified, List<ScanItem> added,
        List<ScanItem> touched)
    {
        modified.RemoveAll(x => cls.DeltaRels.Contains(x.RelPath));
        added.RemoveAll(x => cls.DeltaRels.Contains(x.RelPath));
        touched.RemoveAll(x => cls.DeltaRels.Contains(x.RelPath));
        modified.AddRange(cls.Modified);
        touched.AddRange(cls.Touched);
        added.AddRange(cls.Added);
    }
}
