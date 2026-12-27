local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") wait("x")
	end,
}
return gdclass(Case)
