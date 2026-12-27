local Waiter = {
	extends = "Node",
	class_name = "ChainWaiter",
	who = function(self)
		wait(0.1)
		return "waited"
	end,
	_ready = function(self)
		wait(0.1)
		print("RESULT ready goes on")
	end,
	run = function(self, sig)
		print("RESULT waiter " .. self:who())
		print("RESULT signal " .. tostring(await(sig, 5)))
		print("RESULT by name " .. tostring(await(self.self.get_parent(), "ping", 5)))
		self.done = true
	end,
	is_done = function(self)
		return self.done == true
	end,
}
return gdclass(Waiter)
