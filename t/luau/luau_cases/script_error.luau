local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") error("own error")
	end,
}
return gdclass(Case)
