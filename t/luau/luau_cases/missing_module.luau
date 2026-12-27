local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") require("res://not_there")
	end,
}
return gdclass(Case)
