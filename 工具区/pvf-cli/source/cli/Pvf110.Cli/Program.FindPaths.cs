namespace Pvf110.Cli;

internal static partial class Program
{
    // Catalog-only discovery. Never reads entry bodies or creates an export tree.
    private static int FindPaths(string needle, string prefix)
    {
        needle = needle.Replace('\\', '/').Trim();
        prefix = prefix.Replace('\\', '/').Trim('/');
        if (needle.Length < 3 || needle.Length > 256)
            throw new ArgumentException("find-paths needs a literal path fragment of 3..256 characters");
        var archive = Open();
        int count = 0;
        for (int i = 0; i < archive.Count; ++i)
        {
            string path = archive.FilePath(i);
            if (!path.StartsWith(prefix, StringComparison.OrdinalIgnoreCase) ||
                !path.Contains(needle, StringComparison.OrdinalIgnoreCase)) continue;
            if (++count > 4096)
                throw new InvalidOperationException("find-paths exceeded 4096 names; narrow the literal fragment or prefix");
            Console.WriteLine(path);
        }
        Console.Error.WriteLine($"# find-paths catalog-only matches={count}");
        return 0;
    }
}
