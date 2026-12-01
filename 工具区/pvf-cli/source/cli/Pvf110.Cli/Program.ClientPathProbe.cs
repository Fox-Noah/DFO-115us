using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private sealed class ClientPathNameProbe
    {
        public required string Value { get; init; }
        public int Position { get; set; }
        public uint? BinaryMagic { get; set; }
        public int MatchingCount { get; set; }
        public List<(int Index, uint Magic, string Value)> Matches { get; } = new();
    }

    // Models the ASCII path normalization and name-index lower_bound observed in
    // DFO.exe. It inspects metadata only: no entry body or archive is written.
    private static int ProbeClientPaths(string[] paths)
    {
        if (paths.Length is < 1 or > 16)
            throw new ArgumentException("probe-client-path requires 1 to 16 explicit archive paths");

        var requested = new List<(string Input, string Normalized, ClientPathNameProbe Folder, ClientPathNameProbe Name)>();
        var names = new Dictionary<string, ClientPathNameProbe>(StringComparer.Ordinal);
        foreach (string input in paths)
        {
            if (input.Any(c => c < 0x20 || c > 0x7e))
                throw new ArgumentException("probe-client-path accepts printable ASCII only");
            string path = input.Replace('\\', '/');
            if (path.StartsWith('/') || path.EndsWith('/') || path.Contains("//", StringComparison.Ordinal)
                || path.Split('/').Any(part => part is "." or ".."))
                throw new ArgumentException("probe-client-path requires a normalized relative file path");
            int slash = path.LastIndexOf('/');
            if (slash <= 0 || slash == path.Length - 1)
                throw new ArgumentException("probe-client-path requires a directory and filename");
            // ASCII input makes this independent of the client's locale.
            string normalized = path.ToLowerInvariant();
            string folder = normalized[..slash];
            string name = normalized[(slash + 1)..];
            if (!names.TryGetValue(folder, out ClientPathNameProbe? folderProbe))
                names.Add(folder, folderProbe = new ClientPathNameProbe { Value = folder });
            if (!names.TryGetValue(name, out ClientPathNameProbe? nameProbe))
                names.Add(name, nameProbe = new ClientPathNameProbe { Value = name });
            requested.Add((input, normalized, folderProbe, nameProbe));
        }

        using var archive = Open();
        Pvf110Reader reader = RequirePvf110(archive).Pvf110!;
        byte[] plain = Pvf110HashTable.Decrypt(reader.HashEncrypted);
        int pairCount = Pvf110HashTable.ReadPairCount(plain);
        int uniqueCount = Pvf110HashTable.ReadUniqueCount(plain);
        int tailStart = checked(8 + pairCount * 8);
        if (uniqueCount < 0 || (long)tailStart + (long)uniqueCount * 4 > plain.Length)
            throw new InvalidDataException("invalid Pvf110 HASH name index");

        uint MagicAt(int i) => BitConverter.ToUInt32(plain, checked(tailStart + i * 4));
        string TextAt(int i) => archive.Compiled.Resolve(unchecked((int)MagicAt(i)));
        string Quoted(string s) => JsonSerializer.Serialize(s);

        Console.WriteLine($"probe-client-path format=Pvf110 paths={paths.Length} unique_names={uniqueCount} pairs={pairCount}");
        Console.WriteLine("model=ASCII lowercase, normalized relative path, UTF-16 ordinal lower_bound; does not prove runtime PVF identity or open success");
        foreach (ClientPathNameProbe probe in names.Values)
        {
            int low = 0, high = uniqueCount;
            Console.WriteLine($"name {Quoted(probe.Value)}");
            while (low < high)
            {
                int mid = low + (high - low) / 2;
                string actual = TextAt(mid);
                int comparison = string.CompareOrdinal(actual, probe.Value);
                Console.WriteLine($"  step low={low} high={high} mid={mid} magic=0x{MagicAt(mid):X8} compare={Math.Sign(comparison)} value={Quoted(actual)}");
                if (comparison < 0) low = mid + 1; else high = mid;
            }
            probe.Position = low;
            if (low < uniqueCount && string.Equals(TextAt(low), probe.Value, StringComparison.Ordinal))
                probe.BinaryMagic = MagicAt(low);
            Console.WriteLine($"  result position={low} magic={(probe.BinaryMagic is uint m ? $"0x{m:X8}" : "not_found")}");
            for (int i = Math.Max(0, low - 2); i < Math.Min(uniqueCount, low + 3); i++)
                Console.WriteLine($"  neighbor index={i} magic=0x{MagicAt(i):X8} value={Quoted(TextAt(i))}");
        }

        // The index may contain a name that lower_bound cannot reach. Scan only
        // its metadata and emit bounded exact/case-variant matches for inputs.
        var insensitive = names.Values.ToDictionary(p => p.Value, p => p, StringComparer.OrdinalIgnoreCase);
        for (int i = 0; i < uniqueCount; i++)
        {
            uint magic = MagicAt(i);
            string value = archive.Compiled.Resolve(unchecked((int)magic));
            if (!insensitive.TryGetValue(value, out ClientPathNameProbe? probe)) continue;
            probe.MatchingCount++;
            if (probe.Matches.Count < 16) probe.Matches.Add((i, magic, value));
        }

        foreach (ClientPathNameProbe probe in names.Values)
        {
            Console.WriteLine($"matches {Quoted(probe.Value)} count={probe.MatchingCount} shown={probe.Matches.Count}");
            foreach (var match in probe.Matches)
                Console.WriteLine($"  index={match.Index} magic=0x{match.Magic:X8} exact={string.Equals(match.Value, probe.Value, StringComparison.Ordinal)} value={Quoted(match.Value)}");
        }

        // Restrict pair membership reporting to the requested names and their
        // actual name-pool identities; preserve the name/path orientation.
        var relevantPairs = new HashSet<ulong>();
        foreach (var item in requested)
        {
            foreach (var folder in item.Folder.Matches)
                foreach (var name in item.Name.Matches)
                    relevantPairs.Add(((ulong)folder.Magic << 32) | name.Magic);
            if (item.Folder.BinaryMagic is uint f && item.Name.BinaryMagic is uint n)
                relevantPairs.Add(((ulong)f << 32) | n);
        }
        var fileRows = requested.Select(_ => new List<(int Index, string Path, uint Folder, uint Name)>()).ToArray();
        var fileCounts = new int[requested.Count];
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i).Replace('\\', '/');
            for (int j = 0; j < requested.Count; j++)
            {
                if (!string.Equals(path, requested[j].Normalized, StringComparison.OrdinalIgnoreCase)) continue;
                fileCounts[j]++;
                if (fileRows[j].Count < 16)
                {
                    uint folder = archive.PathMagic(i);
                    uint name = unchecked((uint)archive.NameMagic(i));
                    fileRows[j].Add((i, path, folder, name));
                    relevantPairs.Add(((ulong)folder << 32) | name);
                }
            }
        }

        var presentPairs = new HashSet<ulong>();
        foreach ((uint name, uint folder) in Pvf110HashTable.ReadPairs(plain))
        {
            ulong key = ((ulong)folder << 32) | name;
            if (relevantPairs.Contains(key)) presentPairs.Add(key);
        }

        for (int j = 0; j < requested.Count; j++)
        {
            var item = requested[j];
            bool? binaryPair = item.Folder.BinaryMagic is uint f && item.Name.BinaryMagic is uint n
                ? presentPairs.Contains(((ulong)f << 32) | n) : null;
            Console.WriteLine($"path input={Quoted(item.Input)} normalized={Quoted(item.Normalized)} binary_pair={(binaryPair?.ToString() ?? "unavailable")} file_entries={fileCounts[j]}");
            foreach (var row in fileRows[j])
                Console.WriteLine($"  file index={row.Index} folder=0x{row.Folder:X8} name=0x{row.Name:X8} hash_pair={presentPairs.Contains(((ulong)row.Folder << 32) | row.Name)} path={Quoted(row.Path)}");
            foreach (var folder in item.Folder.Matches)
                foreach (var name in item.Name.Matches)
                    if (presentPairs.Contains(((ulong)folder.Magic << 32) | name.Magic))
                        Console.WriteLine($"  hash_pair folder=0x{folder.Magic:X8} name=0x{name.Magic:X8}");
            if (item.Folder.MatchingCount > item.Folder.Matches.Count || item.Name.MatchingCount > item.Name.Matches.Count || fileCounts[j] > fileRows[j].Count)
                Console.WriteLine("  note=matches_truncated_to_16; omitted identities not checked for pair membership");
        }
        return 0;
    }
    private sealed record ClientPathAuditRow(int Index, string Path, string Normalized,
        uint Folder, uint Name, uint? SelectedFolder, uint? SelectedName);

    // Metadata-only audit of the live name index and an explicitly bounded
    // file-table prefix. Does not read entry bodies or generate an export.
    private static int AuditClientPathIndex(string[] args)
    {
        if (args.Length != 1 || args[0].Any(c => c < 0x20 || c > 0x7e))
            throw new ArgumentException("audit-client-path-index requires one ASCII directory prefix");
        string prefix = args[0].Replace('\\', '/').Trim('/').ToLowerInvariant() + "/";
        if (prefix == "/" || prefix.Split('/').Any(s => s is "." or ".."))
            throw new ArgumentException("invalid audit prefix");

        using var archive = Open();
        Pvf110Reader reader = RequirePvf110(archive).Pvf110!;
        byte[] plain = Pvf110HashTable.Decrypt(reader.HashEncrypted);
        int pairs = Pvf110HashTable.ReadPairCount(plain);
        int count = Pvf110HashTable.ReadUniqueCount(plain);
        int start = checked(8 + pairs * 8);
        if (count < 0 || (long)start + (long)count * 4 > plain.Length)
            throw new InvalidDataException("invalid Pvf110 HASH name index");
        uint Magic(int i) => BitConverter.ToUInt32(plain, checked(start + i * 4));
        bool Valid(uint magic)
        {
            if (magic == uint.MaxValue) return false;
            return (magic & 1) == 0
                ? (long)(magic >> 1) < reader.Utf8Pool.Length
                : (long)(magic >> 1) * 2 + 1 < reader.Utf16Pool.Length;
        }
        string Value(int i) => archive.Compiled.Resolve(unchecked((int)Magic(i)));
        string Quote(string s) => JsonSerializer.Serialize(s);

        int inversions = 0, duplicateMagic = 0, adjacentEqualText = 0, invalidMagic = 0;
        var seen = new HashSet<uint>();
        string? previous = null;
        var examples = new List<string>();
        for (int i = 0; i < count; i++)
        {
            uint magic = Magic(i);
            if (!seen.Add(magic))
            {
                duplicateMagic++;
                if (examples.Count < 12) examples.Add($"duplicate_magic index={i} magic=0x{magic:X8}");
            }
            if (!Valid(magic))
            {
                invalidMagic++;
                if (examples.Count < 12) examples.Add($"invalid_magic index={i} magic=0x{magic:X8}");
                previous = null;
                continue;
            }
            string current = Value(i);
            if (previous != null)
            {
                int cmp = string.CompareOrdinal(previous, current);
                if (cmp > 0)
                {
                    inversions++;
                    if (examples.Count < 12)
                        examples.Add($"inversion index={i} previous={Quote(previous)} current={Quote(current)}");
                }
                if (cmp == 0)
                {
                    adjacentEqualText++;
                    if (examples.Count < 12)
                        examples.Add($"equal_text index={i} previous_magic=0x{Magic(i - 1):X8} magic=0x{magic:X8} value={Quote(current)}");
                }
            }
            previous = current;
        }
        Console.WriteLine($"tail entries={count} pairs={pairs} ordinal_inversions={inversions} duplicate_magic={duplicateMagic} adjacent_equal_text={adjacentEqualText} invalid_magic={invalidMagic}");
        foreach (string example in examples) Console.WriteLine("  " + example);
        if (invalidMagic != 0) throw new InvalidDataException("invalid tail magic prevents reliable lower_bound audit");

        var nameCache = new Dictionary<string, uint?>(StringComparer.Ordinal);
        var missing = new HashSet<string>(StringComparer.Ordinal);
        uint? Find(string target)
        {
            if (nameCache.TryGetValue(target, out uint? result)) return result;
            int low = 0, high = count;
            while (low < high)
            {
                int mid = low + (high - low) / 2;
                if (string.CompareOrdinal(Value(mid), target) < 0) low = mid + 1; else high = mid;
            }
            result = low < count && string.Equals(Value(low), target, StringComparison.Ordinal) ? Magic(low) : null;
            nameCache.Add(target, result);
            if (result == null) missing.Add(target);
            return result;
        }

        var rows = new List<ClientPathAuditRow>();
        var pathCounts = new Dictionary<string, int>(StringComparer.Ordinal);
        var wantedPairs = new HashSet<ulong>();
        int unsupported = 0, unsupportedNonAscii = 0, unsupportedNonNormalized = 0;
        var unsupportedExamples = new List<string>();
        for (int i = 0; i < archive.Count; i++)
        {
            string path = archive.FilePath(i).Replace('\\', '/');
            if (!path.StartsWith(prefix, StringComparison.OrdinalIgnoreCase)) continue;
            if (path.Any(c => c < 0x20 || c > 0x7e))
            {
                unsupported++; unsupportedNonAscii++;
                if (unsupportedExamples.Count < 12) unsupportedExamples.Add($"non_ascii index={i} path={Quote(path)}");
                continue;
            }
            string norm = path.ToLowerInvariant();
            int slash = norm.LastIndexOf('/');
            if (slash <= 0 || slash == norm.Length - 1 || norm.Contains("//", StringComparison.Ordinal)
                || norm.Split('/').Any(s => s is "." or ".."))
            {
                unsupported++; unsupportedNonNormalized++;
                if (unsupportedExamples.Count < 12) unsupportedExamples.Add($"non_normalized index={i} path={Quote(path)}");
                continue;
            }
            uint? folder = Find(norm[..slash]);
            uint? name = Find(norm[(slash + 1)..]);
            if (folder is uint f && name is uint n) wantedPairs.Add(((ulong)f << 32) | n);
            rows.Add(new ClientPathAuditRow(i, path, norm, archive.PathMagic(i), unchecked((uint)archive.NameMagic(i)), folder, name));
            pathCounts.TryGetValue(norm, out int npaths);
            pathCounts[norm] = npaths + 1;
        }

        var unreachable = new HashSet<string>(StringComparer.Ordinal);
        for (int i = 0; i < count && unreachable.Count < missing.Count; i++)
        {
            string value = Value(i);
            if (missing.Contains(value)) unreachable.Add(value);
        }
        var pairCounts = new Dictionary<ulong, int>();
        foreach ((uint name, uint folder) in Pvf110HashTable.ReadPairs(plain))
        {
            ulong key = ((ulong)folder << 32) | name;
            if (!wantedPairs.Contains(key)) continue;
            pairCounts.TryGetValue(key, out int old);
            pairCounts[key] = old + 1;
        }

        var stats = new Dictionary<string, int>(StringComparer.Ordinal);
        var shown = new Dictionary<string, int>(StringComparer.Ordinal);
        int localEpicRows = 0;
        foreach (ClientPathAuditRow row in rows)
        {
            int slash = row.Normalized.LastIndexOf('/');
            string folderText = row.Normalized[..slash], nameText = row.Normalized[(slash + 1)..];
            string status;
            if (pathCounts[row.Normalized] != 1) status = "normalized_collision";
            else if (row.SelectedFolder == null || row.SelectedName == null)
            {
                bool hasUnreachable = (row.SelectedFolder == null && unreachable.Contains(folderText))
                    || (row.SelectedName == null && unreachable.Contains(nameText));
                status = hasUnreachable ? "name_binary_unreachable" : "name_absent";
            }
            else
            {
                ulong key = ((ulong)row.SelectedFolder.Value << 32) | row.SelectedName.Value;
                pairCounts.TryGetValue(key, out int occurrences);
                if (occurrences == 0) status = "selected_pair_absent";
                else if (occurrences > 1) status = "selected_pair_duplicate";
                else if (row.SelectedFolder.Value != row.Folder || row.SelectedName.Value != row.Name) status = "selected_identity_differs";
                else status = "metadata_reachable";
            }
            stats.TryGetValue(status, out int current);
            stats[status] = current + 1;
            bool localEpic = row.Normalized.StartsWith("passiveobject/equipmentpassiveobject/localepic/", StringComparison.Ordinal);
            if (localEpic) localEpicRows++;
            shown.TryGetValue(status, out int alreadyShown);
            if (localEpic || (status != "metadata_reachable" && alreadyShown < 12))
            {
                Console.WriteLine($"  entry scope={(localEpic ? "localepic" : "example")} status={status} index={row.Index} path={Quote(row.Path)} folder=0x{row.Folder:X8} name=0x{row.Name:X8} selected_folder={(row.SelectedFolder is uint f ? $"0x{f:X8}" : "missing")} selected_name={(row.SelectedName is uint n ? $"0x{n:X8}" : "missing")}");
                shown[status] = alreadyShown + 1;
            }
        }
        Console.WriteLine($"scope prefix={Quote(prefix)} entries={rows.Count} unsupported={unsupported} unsupported_non_ascii={unsupportedNonAscii} unsupported_non_normalized={unsupportedNonNormalized} localepic_entries={localEpicRows} distinct_normalized_names={nameCache.Count}");
        foreach (string example in unsupportedExamples) Console.WriteLine("  unsupported " + example);
        foreach (var stat in stats.OrderBy(x => x.Key, StringComparer.Ordinal))
            Console.WriteLine($"  {stat.Key}={stat.Value}");
        Console.WriteLine("model=ASCII paths and UTF-16 ordinal index; metadata only; runtime loaded archive and client behavior not observed");
        return 0;
    }
}
