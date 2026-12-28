using Godot;

public partial class Main : Node
{
    public override void _Ready()
    {
        GD.Print("C# runs on " + System.Runtime.InteropServices.RuntimeInformation.FrameworkDescription);
        System.IO.File.WriteAllText(System.IO.Path.Combine(OS.GetExecutablePath().GetBaseDir(), "csharp.txt"), "C# runs");
    }
}
