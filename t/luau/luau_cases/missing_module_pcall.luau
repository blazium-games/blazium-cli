local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") local ok, text = pcall(function() require("res://not_there") end) print("CAUGHT", ok, text)
	end,
}
return gdclass(Case)
