using System.Globalization;
using System.Text;

namespace Pvf110.Core;

/// <summary>
/// Headless decoder of the protocol consumed by BinaryAniCompiler.DecompileBinaryAni.
/// It retains every known source field and rejects unknown tags/truncation.
/// </summary>
public sealed class ClassicBinaryAni
{
    public sealed record Cell(byte Type, int Value = 0, string? Text = null);
    public List<Cell> Cells { get; } = new();
    public List<string> RuntimeUnhandledFields { get; } = new();
    public int FrameCount { get; private set; }
    public int ConsumedBytes { get; private set; }
    public int PaddingBytes { get; private set; }
    private static readonly string[] Effects = { "NONE", "DODGE", "LINEARDODGE", "DARK", "XOR", "MONOCHROME", "SPACEDISTORT" };
    private static readonly string[] DamageTypes = { "NORMAL", "SUPERARMOR", "UNBREAKABLE" };

    private void Label(string text) => Cells.Add(new(3, Text: text));
    private void Int(int value) => Cells.Add(new(0, value));
    private void Float(float value)
    {
        if (!float.IsFinite(value)) throw new InvalidDataException("non-finite binary ANI float");
        Cells.Add(new(2, BitConverter.SingleToInt32Bits(value)));
    }
    private void Text(string value) => Cells.Add(new(6, Text: value));
    private void Unhandled(string field)
    {
        if (!RuntimeUnhandledFields.Contains(field)) RuntimeUnhandledFields.Add(field);
    }

    public static ClassicBinaryAni Decode(byte[] data)
    {
        var result = new ClassicBinaryAni();
        using var input = new BinaryReader(new MemoryStream(data), Encoding.ASCII);
        result.FrameCount = input.ReadUInt16();
        int imageCount = input.ReadUInt16();
        var images = new string[imageCount];
        for (int i = 0; i < images.Length; i++) images[i] = ReadString(input);
        int globalCount = input.ReadUInt16();
        for (int i = 0; i < globalCount; i++)
        {
            ushort code = input.ReadUInt16();
            switch (code)
            {
                case 0: result.Label("[LOOP]"); result.Int(input.ReadByte()); break;
                case 1: result.Label("[SHADOW]"); result.Int(input.ReadByte()); break;
                case 3: result.Label("[COORD]"); result.Int(input.ReadUInt16()); result.Unhandled("global COORD"); break;
                case 28: result.Label("[OPERATION]"); result.Int(input.ReadUInt16()); result.Unhandled("global OPERATION"); break;
                case 18:
                    result.Label("[SPECTRUM]"); result.Int(input.ReadByte());
                    result.Label("[SPECTRUM TERM]"); result.Int(input.ReadInt32());
                    result.Label("[SPECTRUM LIFE TIME]"); result.Int(input.ReadInt32());
                    result.Label("[SPECTRUM COLOR]");
                    for (int j = 0; j < 4; j++) result.Int(input.ReadByte());
                    result.Label("[SPECTRUM EFFECT]"); result.Text(ReadEnum(input, Effects));
                    result.Unhandled("global SPECTRUM");
                    break;
                default: throw Unknown("global", code, input);
            }
        }
        result.Label("[FRAME MAX]"); result.Int(result.FrameCount);
        for (int frame = 0; frame < result.FrameCount; frame++)
        {
            result.Label($"[FRAME{frame:D3}]");
            int boxCount = input.ReadUInt16();
            for (int i = 0; i < boxCount; i++)
            {
                ushort code = input.ReadUInt16();
                if (code is not (14 or 15)) throw Unknown($"frame {frame} box", code, input);
                result.Label(code == 14 ? "[DAMAGE BOX]" : "[ATTACK BOX]");
                for (int j = 0; j < 6; j++) result.Int(input.ReadInt32());
            }
            short image = input.ReadInt16();
            result.Label("[IMAGE]");
            if (image >= 0)
            {
                if (image >= images.Length) throw new InvalidDataException($"binary ANI frame {frame} image table index {image} out of bounds");
                result.Text(images[image]); result.Int(input.ReadUInt16());
            }
            else
            {
                if (image != -1) throw new InvalidDataException($"unsupported binary ANI image sentinel {image}");
                result.Text(""); result.Int(0);
            }
            result.Label("[IMAGE POS]"); result.Int(input.ReadInt32()); result.Int(input.ReadInt32());
            int fieldCount = input.ReadUInt16();
            for (int i = 0; i < fieldCount; i++)
            {
                ushort code = input.ReadUInt16();
                switch (code)
                {
                    case 0: result.Label("[LOOP]"); result.Int(input.ReadByte()); result.Unhandled("frame LOOP"); break;
                    case 1: result.Label("[SHADOW]"); result.Int(input.ReadByte()); result.Unhandled("frame SHADOW"); break;
                    case 3: result.Label("[COORD]"); result.Int(input.ReadUInt16()); result.Unhandled("frame COORD"); break;
                    case 7: result.Label("[IMAGE RATE]"); result.Float(input.ReadSingle()); result.Float(input.ReadSingle()); break;
                    case 8: result.Label("[IMAGE ROTATE]"); result.Float(input.ReadSingle()); result.Unhandled("IMAGE ROTATE"); break;
                    case 9:
                        result.Label("[RGBA]");
                        for (int j = 0; j < 4; j++) result.Int(input.ReadByte());
                        break;
                    case 10: result.Label("[INTERPOLATION]"); result.Int(input.ReadByte()); break;
                    case 11:
                    {
                        result.Label("[GRAPHIC EFFECT]");
                        ushort effect = input.ReadUInt16();
                        if (effect >= Effects.Length) throw new InvalidDataException($"unknown binary ANI effect {effect}");
                        result.Text(Effects[effect]);
                        if (effect == 5)
                        {
                            for (int j = 0; j < 3; j++) result.Int(input.ReadByte());
                            result.Unhandled("GRAPHIC EFFECT MONOCHROME parameters");
                        }
                        else if (effect == 6)
                        {
                            result.Int(input.ReadInt16()); result.Int(input.ReadInt16());
                            result.Unhandled("GRAPHIC EFFECT SPACEDISTORT parameters");
                        }
                        break;
                    }
                    case 12: result.Label("[DELAY]"); result.Int(input.ReadInt32()); break;
                    case 13: result.Label("[DAMAGE TYPE]"); result.Text(ReadEnum(input, DamageTypes)); break;
                    case 16: result.Label("[PLAY SOUND]"); result.Text(ReadString(input)); break;
                    case 17: result.Label("[PRELOAD]"); result.Int(1); result.Unhandled("PRELOAD"); break;
                    case 23: result.Label("[SET FLAG]"); result.Int(input.ReadInt32()); break;
                    case 24:
                    {
                        ushort flip = input.ReadUInt16();
                        if (flip is < 1 or > 3) throw new InvalidDataException($"unknown binary ANI FLIP TYPE {flip}");
                        // Existing enum: HORIZON=1, VERTICAL=2, ALL=3.
                        // Export equivalent axes understood by the runtime.
                        if ((flip & 1) != 0) { result.Label("[FLIP X]"); result.Int(1); }
                        if ((flip & 2) != 0) { result.Label("[FLIP Y]"); result.Int(1); }
                        break;
                    }
                    case 25: result.Label("[LOOP START]"); result.Unhandled("LOOP START"); break;
                    case 26: result.Label("[LOOP END]"); result.Int(input.ReadInt32()); result.Unhandled("LOOP END"); break;
                    case 27:
                        result.Label("[CLIP]");
                        for (int j = 0; j < 4; j++) result.Int(input.ReadInt16());
                        break;
                    default: throw Unknown($"frame {frame}", code, input);
                }
            }
        }
        result.ConsumedBytes = checked((int)input.BaseStream.Position);
        int trailing = data.Length - result.ConsumedBytes;
        // PvfFile.Data carries up to three zero alignment bytes in the GUI;
        // CLI ReadEntry is exact-sized. Other trailing bytes are unsupported.
        if (trailing > 3 || data.AsSpan(result.ConsumedBytes).IndexOfAnyExcept((byte)0) >= 0)
            throw new InvalidDataException($"binary ANI has unsupported trailing data at {result.ConsumedBytes}: {trailing} bytes");
        result.PaddingBytes = trailing;
        return result;
    }

    private static Exception Unknown(string scope, ushort code, BinaryReader input)
        => new InvalidDataException($"unknown binary ANI {scope} field {code} at {input.BaseStream.Position - 2}");

    private static string ReadString(BinaryReader input)
    {
        int length = input.ReadInt32();
        if (length < 0 || length > input.BaseStream.Length - input.BaseStream.Position)
            throw new InvalidDataException("invalid binary ANI string length");
        byte[] bytes = input.ReadBytes(length);
        if (bytes.Any(value => value > 127)) throw new InvalidDataException("non-ASCII binary ANI string is not supported by the original decoder");
        return Encoding.ASCII.GetString(bytes);
    }

    private static string ReadEnum(BinaryReader input, string[] names)
    {
        ushort value = input.ReadUInt16();
        if (value >= names.Length) throw new InvalidDataException($"unknown binary ANI enum value {value}");
        return names[value];
    }

    public string ToScriptText()
    {
        var output = new StringBuilder("#PVF_File\r\n");
        foreach (Cell cell in Cells)
        {
            if (cell.Type == 3) output.Append(cell.Text).Append("\r\n");
            else if (cell.Type == 6) output.Append('\t').Append('`').Append(Escape(cell.Text ?? "")).Append("`\r\n");
            else if (cell.Type == 2)
            {
                string value = BitConverter.Int32BitsToSingle(cell.Value).ToString("R", CultureInfo.InvariantCulture);
                if (!value.Contains('.') && !value.Contains('E')) value += ".0";
                output.Append('\t').Append(value).Append("\r\n");
            }
            else output.Append('\t').Append(cell.Value).Append("\r\n");
        }
        return output.ToString();
    }

    private static string Escape(string value)
        => value.Replace("\\", "\\\\").Replace("\r", "\\r").Replace("\n", "\\n").Replace("\t", "\\t").Replace("`", "\\`");
}
