using System;
using Godot;

public partial class Player : Node
{
    private int _frames;

    public override void _Ready()
    {
        throw new InvalidOperationException("marigold@example.com");
    }

    public override void _Process(double delta)
    {
        _frames++;
        if (_frames == 3)
            int.Parse("marigold");
        if (_frames == 5)
            Rules.Check();
        if (_frames == 7)
            Later();
    }

    private async void Later()
    {
        await ToSignal(GetTree(), SceneTree.SignalName.ProcessFrame);
        object nothing = null;
        nothing.ToString();
    }
}
