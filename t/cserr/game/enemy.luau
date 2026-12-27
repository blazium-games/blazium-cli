local Enemy = { extends = "Node" }
local frames = 0

function Enemy:_ready()
	local x = nil
	print(x.marigold)
end

function Enemy:_process(delta)
	frames += 1
	if frames == 3 then
		error("marigold@example.com")
	end
end

function Enemy:hit()
	local y = nil
	return y.z
end

return gdclass(Enemy)
