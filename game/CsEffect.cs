using Godot;
public partial class CsEffect : AudioEffect
{
    public override AudioEffectInstance _Instantiate() => new CsEffectInstance();
}
