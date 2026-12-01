using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    // Targeted diagnostic only: unknown tags are reported, not reinterpreted.
    private static int StoryCellProbe(string pathList)
    {
        var a = Open();
        foreach (string path in File.ReadLines(pathList).Select(NormalizeArchivePath).Where(s => s.Length > 0))
        {
            int i = FindEntryIndex(a, path);
            if (i < 0) throw new InvalidDataException("missing probe entry: " + path);
            byte[] body = a.ReadEntry(i);
            var unknown = new List<object>();
            for (int p = 0; a.DataType(i) == 1 && p + 5 <= body.Length; p += 5)
            {
                byte tag = body[p];
                if (tag is 0 or 2 or 3 or 6 or 8) continue;
                int v = BitConverter.ToInt32(body, p + 1);
                string candidate=a.Compiled.Resolve(v);
                unknown.Add(new { offset=p, tag, value=v, pool_candidate=candidate[..Math.Min(candidate.Length,1024)] });
            }
            Console.WriteLine(JsonSerializer.Serialize(new { path, type=a.DataType(i), size=body.Length, unknown }));
        }
        return 0;
    }

    private sealed class CellImportManifest
    {
        public string TargetSha256 { get; set; } = "";
        public List<CellImportRow> Entries { get; set; } = new();
    }
    private sealed class CellImportRow
    {
        public string Path { get; set; } = "";
        public string ExpectedBodySha256 { get; set; } = "";
        public bool ExpectedAbsent { get; set; }
        public List<ImportedCell> Cells { get; set; } = new();
        public string? Utf16Append { get; set; }
    }
    private sealed class ImportedCell
    {
        public byte Type { get; set; }
        public int Value { get; set; }
        public string? Text { get; set; }
        public string? Reference { get; set; }
        public int? TargetRawOffset { get; set; }
    }

    // Import semantic cells emitted by the official CLI, not foreign name-pool
    // offsets. No source archive is parsed by a task helper. Unknown cell tags
    // can only preserve a guarded literal already present in the destination.
    private static int ImportCells(string manifestPath, string outDir, bool check)
    {
        var options = new JsonSerializerOptions { PropertyNameCaseInsensitive=true };
        var manifest = JsonSerializer.Deserialize<CellImportManifest>(File.ReadAllText(manifestPath),options)
            ?? throw new InvalidDataException("empty cell import manifest");
        if (manifest.Entries.Count == 0 || manifest.TargetSha256.Length != 64)
            throw new InvalidDataException("cell import requires explicit entries and target SHA256");
        string sourceHash;
        using (var s = File.OpenRead(PvfPath)) sourceHash=Convert.ToHexString(SHA256.HashData(s)).ToLowerInvariant();
        if (!string.Equals(sourceHash,manifest.TargetSha256,StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("current target archive changed before import");
        var a=Open();
        if (a.Pvf110 == null) throw new InvalidOperationException("import-cells currently supports Pvf110 destinations only");
        var r=a.Pvf110;
        // Filename/folder magic must be canonical in the native lookup table.
        // Reuse existing strings, including tags and paths, before appending.
        var pool=Pvf110NamePool.FromReader(r, enableLookupIndex:true);
        var strings=new Dictionary<string,int>(StringComparer.Ordinal);
        int Intern(string text)
        {
            if (!strings.TryGetValue(text,out int value)) strings[text]=value=pool.GetOrAdd(text);
            return value;
        }
        var edits=new Dictionary<int,byte[]>();
        var additions=new List<Pvf110Addition>();
        var wanted=manifest.Entries.ToDictionary(row=>NormalizeArchivePath(row.Path),StringComparer.OrdinalIgnoreCase);
        var lookup=new Dictionary<string,int>(StringComparer.OrdinalIgnoreCase);
        for (int i=0;i<a.Count;i++)
        {
            string path=a.FilePath(i);
            if (wanted.ContainsKey(path)) lookup[path]=i;
        }
        foreach (var (path,row) in wanted)
        {
            if(path.Length==0 || path.Split('/').Any(p=>p is "" or "." or ".."))
                throw new InvalidDataException("invalid imported path");
            bool found=lookup.TryGetValue(path,out int index);
            if(row.ExpectedAbsent && (found || row.ExpectedBodySha256.Length!=0))
                throw new InvalidDataException("addition target exists or has contradictory guard: "+path);
            bool appendText = row.Utf16Append is not null;
            if (appendText && (row.ExpectedAbsent || row.Cells.Count != 0))
                throw new InvalidDataException("UTF16 append cannot add an entry or mix cells: " + path);
            if (!row.ExpectedAbsent && (!found || a.DataType(index)!=(appendText ? 3 : 1)))
                throw new InvalidDataException("import target has an unsupported or changed data type: "+path);
            byte[] before=row.ExpectedAbsent ? Array.Empty<byte>() : a.ReadEntry(index);
            string hash=Convert.ToHexString(SHA256.HashData(before)).ToLowerInvariant();
            if (!row.ExpectedAbsent && !string.Equals(hash,row.ExpectedBodySha256,StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("target body changed: "+path);
            if (appendText)
            {
                edits[index]=AppendTerminatedUtf16(before,row.Utf16Append!);
                continue;
            }
            byte[] content=new byte[checked(row.Cells.Count*5)];
            for(int j=0;j<row.Cells.Count;j++)
            {
                var cell=row.Cells[j];
                if(cell.Type is not (0 or 2 or 3 or 5 or 6 or 7 or 8))
                {
                    int offset=cell.TargetRawOffset ?? -1;
                    if(offset<0 || offset%5!=0 || offset+5>before.Length || before[offset]!=cell.Type || BitConverter.ToInt32(before,offset+1)!=cell.Value)
                        throw new InvalidDataException($"unproven foreign cell type {cell.Type} in {path} at {j}");
                }
                int value=cell.Value;
                // 5/7 are command-name/separator strings, not literal key IDs:
                // e.g. (UP), (SKILL), comma. Re-intern rather than copying
                // the foreign pool offset, exactly as for the other strings.
                if(cell.Type is 3 or 5 or 6 or 7 or 8)
                    value=Intern(cell.Type==8 ? cell.Reference ?? cell.Text ?? throw new InvalidDataException("missing reference") : cell.Text ?? throw new InvalidDataException("missing string"));
                if(cell.Type==2 && !float.IsFinite(BitConverter.Int32BitsToSingle(value)))
                    throw new InvalidDataException("non-finite imported float");
                content[j*5]=cell.Type;
                BitConverter.TryWriteBytes(content.AsSpan(j*5+1,4),value);
            }
            if(row.ExpectedAbsent) additions.Add(new Pvf110Addition(path,content,1));
            else edits[index]=content;
        }
        Console.WriteLine($"import-cells plan: entries={edits.Count} additions={additions.Count} strings={strings.Count} check={check}");
        if(check) return 0;
        Directory.CreateDirectory(outDir);
        string output=Path.Combine(outDir,"Script.pvf"),skPath=Path.Combine(outDir,"sk.dat");
        if(File.Exists(output) || File.Exists(skPath)) throw new IOException("cell import output already exists");
        bool madeOutput=false,madeSk=false;
        try
        {
            byte[] sk;
            using(var stream=new FileStream(output,FileMode.CreateNew,FileAccess.ReadWrite,FileShare.None,1<<20))
            {
                madeOutput=true;
                (_,sk)=Pvf110Rebuilder.RebuildToStream(r,stream,e=>edits.TryGetValue(e.Index,out var b)?b:r.ReadEntry(e),
                    new BatchProgressReporter(),e=>edits.ContainsKey(e.Index),additions:additions,namePool:pool);
            }
            using(var file=new FileStream(skPath,FileMode.CreateNew,FileAccess.Write,FileShare.None))
            {madeSk=true;file.Write(sk);}
            var verify=Pvf110Reader.OpenPvf(output,skPath,ClientExePath);
            VerifySemanticImport(r,verify,edits,additions);
            foreach(var (index,content) in edits)
                if(!verify.ReadEntry(verify.Entries[index]).AsSpan().SequenceEqual(content))
                    throw new InvalidDataException("cell import reread mismatch");
            Console.WriteLine($"import-cells verified={edits.Count} sk_unchanged={sk.AsSpan().SequenceEqual(r.SkDatBytes)} output={output}");
        }
        catch
        {
            if(madeSk) File.Delete(skPath);
            if(madeOutput) File.Delete(output);
            throw;
        }
        return 0;
    }

    // Type-3 COS data is literal UTF16 text, not type-1 name-pool cells. Keep
    // every old byte except its terminal NUL; append one explicitly guarded
    // text block and restore that terminator. No foreign pool offsets enter.
    private static byte[] AppendTerminatedUtf16(byte[] before, string text)
    {
        if (before.Length < 2 || before.Length % 2 != 0 || before[^2] != 0 || before[^1] != 0)
            throw new InvalidDataException("UTF16 target must have one terminal NUL");
        var encoding = new UnicodeEncoding(false, false, true);
        string original;
        byte[] appended;
        try
        {
            original=encoding.GetString(before.AsSpan(0,before.Length-2));
            appended=encoding.GetBytes(text);
        }
        catch (DecoderFallbackException e) { throw new InvalidDataException("invalid UTF16 target",e); }
        catch (EncoderFallbackException e) { throw new InvalidDataException("invalid UTF16 append",e); }
        if (original.Contains('\0') || text.Contains('\0') || text.Length == 0 ||
            text[0] is not ('\r' or '\n') || appended.Length > 1<<20)
            throw new InvalidDataException("UTF16 append requires a nonempty separated block without embedded NUL");
        var result=new byte[checked(before.Length+appended.Length)];
        before.AsSpan(0,before.Length-2).CopyTo(result);
        appended.CopyTo(result,before.Length-2);
        return result;
    }

    private static int ImportUtf16AppendTest()
    {
        int assertions=0;
        void Assert(bool value) { if (!value) throw new Exception("UTF16 append assertion failed"); assertions++; }
        void Reject(byte[] before,string text)
        {
            try { AppendTerminatedUtf16(before,text); }
            catch (InvalidDataException) { assertions++; return; }
            throw new Exception("UTF16 append accepted invalid data");
        }
        var encoding=new UnicodeEncoding(false,false,true);
        byte[] before=encoding.GetBytes("[旧定义]\r\nani old\r\n\0");
        const string block="\r\n[WillOfFist]\r\nani new\r\n";
        byte[] after=AppendTerminatedUtf16(before,block);
        Assert(after.AsSpan(0,before.Length-2).SequenceEqual(before.AsSpan(0,before.Length-2)));
        Assert(after[^2]==0 && after[^1]==0);
        Assert(after.Length==before.Length+encoding.GetByteCount(block));
        Assert(encoding.GetString(after)=="[旧定义]\r\nani old\r\n"+block+"\0");
        Reject(Array.Empty<byte>(),block);
        Reject(new byte[]{0},block);
        Reject(new byte[]{1,0},block);
        Reject(new byte[]{0,0,0},block);
        Reject(new byte[]{0,0,0,0},block);
        Reject(new byte[]{0,216,0,0},block);
        Reject(before,"");
        Reject(before,"[no separator]");
        Reject(before,"\nembedded\0NUL");
        Reject(before,"\n\uD800");
        Reject(before,"\n"+new string('a',1<<20));
        Console.WriteLine($"import UTF16 append tests passed: assertions={assertions}; no archive opened or generated");
        return 0;
    }

    private static void VerifySemanticImport(Pvf110Reader original,Pvf110Reader rebuilt,Dictionary<int,byte[]> edits,List<Pvf110Addition> additions)
    {
        if(original.Entries.Count+additions.Count!=rebuilt.Entries.Count || original.Groups.Count+(additions.Count>0?1:0)!=rebuilt.Groups.Count)
            throw new InvalidDataException("semantic import changed archive layout");
        if(additions.Count==0 && !original.HashEncrypted.AsSpan().SequenceEqual(rebuilt.HashEncrypted))
            throw new InvalidDataException("semantic import changed unchanged hash table");
        if(additions.Count>0)
        {
            var pairs=rebuilt.Entries.Skip(original.Entries.Count).Select(e=>(unchecked((uint)e.NameOffset),unchecked((uint)e.PathOffset))).ToList();
            string? error=Pvf110HashTable.VerifyAppend(Pvf110HashTable.Decrypt(original.HashEncrypted),Pvf110HashTable.Decrypt(rebuilt.HashEncrypted),pairs,rebuilt.Entries.Count);
            if(error!=null) throw new InvalidDataException("semantic import hash append mismatch: "+error);
            for(int k=0;k<additions.Count;k++)
            {
                var entry=rebuilt.Entries[original.Entries.Count+k];
                if(entry.DataType!=1 || entry.ChunkIndex!=original.Groups.Count || !NormalizeArchivePath(rebuilt.FilePath(entry)).Equals(additions[k].Path,StringComparison.OrdinalIgnoreCase) || !rebuilt.ReadEntry(entry).AsSpan().SequenceEqual(additions[k].Content))
                    throw new InvalidDataException("semantic import addition identity/body mismatch");
            }
        }
        if(!rebuilt.Utf8Pool.AsSpan().StartsWith(original.Utf8Pool) || !rebuilt.Utf16Pool.AsSpan().StartsWith(original.Utf16Pool))
            throw new InvalidDataException("semantic import moved existing strings");
        for(int i=0;i<original.Entries.Count;i++)
        {
            var a=original.Entries[i];var b=rebuilt.Entries[i];
            if(a.NameOffset!=b.NameOffset || a.PathOffset!=b.PathOffset || a.DataType!=b.DataType)
                throw new InvalidDataException("semantic import changed entry identity");
            int expectedSize=edits.TryGetValue(i,out var changed)?changed.Length:checked((int)a.DataSize);
            if(b.DataSize!=expectedSize || a.ChunkIndex!=b.ChunkIndex)
                throw new InvalidDataException("semantic import changed undeclared entry metadata");
        }
        // Content verification includes every entry in each rewritten group.
        var touched=edits.Keys.Select(i=>original.Entries[i].ChunkIndex).ToHashSet();
        foreach(int group in touched)
        {
            foreach(var entry in original.Entries.Where(e=>e.ChunkIndex==group))
            {
                byte[] expected=edits.TryGetValue(entry.Index,out var value)?value:original.ReadEntry(entry);
                if(!rebuilt.ReadEntry(rebuilt.Entries[entry.Index]).AsSpan().SequenceEqual(expected))
                    throw new InvalidDataException("semantic import changed an undeclared body");
            }
        }
        for(int group=0;group<original.Groups.Count;group++)
        {
            if(touched.Contains(group))continue;
            int oldStart=group==0?0:original.Groups[group-1].cumulative;
            int newStart=group==0?0:rebuilt.Groups[group-1].cumulative;
            int oldSize=original.Groups[group].cumulative-oldStart;
            int newSize=rebuilt.Groups[group].cumulative-newStart;
            if(oldSize!=newSize || !original.Stream.AsSpan(original.Layout.BodyOffset+oldStart,oldSize).SequenceEqual(rebuilt.Stream.AsSpan(rebuilt.Layout.BodyOffset+newStart,newSize)))
                throw new InvalidDataException("semantic import changed an untouched encrypted group");
        }
        Console.WriteLine($"semantic import verified: touched_groups={touched.Count} untouched_groups={original.Groups.Count-touched.Count} hash_existing_pairs_preserved=true original_strings_preserved=true additions={additions.Count}");
    }
}
