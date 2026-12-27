local Case = {
	extends = "Node",
	run = function(self)
		print("RUNNING") self.self.not_a_property = 1
	end,
}
return gdclass(Case)
