using Godot;
public partial class CsStream : AudioStream
{
    public override AudioStreamPlayback _InstantiatePlayback() => new CsPlayback();
}
