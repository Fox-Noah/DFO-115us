using Pvf110.Core;

namespace Pvf110.Cli;

internal static partial class Program
{
    private static int ServeJsonRecords()
    {
        using var archive = Open();
        using Stream input = Console.OpenStandardInput();
        using Stream output = Console.OpenStandardOutput();
        return PvfJsonRecords.Serve(archive, input, output, Console.Error);
    }
}
