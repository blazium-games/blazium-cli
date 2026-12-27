local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") wait(0.1)
	end,
}
return gdclass(Case)
