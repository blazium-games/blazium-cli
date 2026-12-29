(()=>{
let previous, current;
window.inject = (kind, data) => current(kind, JSON.stringify(data));
window.Blazium = {
  version: "1.6.0",
  godotOnEvent(fn) {
    previous = current;
    current = fn;
    fn("lobby.message", '{"op":"startup"}');
  },
  godotCall(name, raw, reply) {
    const params = JSON.parse(raw);
    setTimeout(() => {
      if (name === "lobby.create" || name === "lobby.join") {
        if (name === "lobby.join" && params.lobby_id !== "probe") throw Error("wrong ID");
        if (previous) previous("lobby.message", '{"op":"stale"}');
        window.inject("lobby.message", {op:"seated"});
        reply({ok:true,data:{lobby_id:"probe"}});
      } else if (name === "lobby.chat") {
        window.inject("lobby.message", {id:"chat_notif_1",ok:true,payload:params});
        reply({ok:true,data:{}});
      } else if (name === "lobby.forget") {
        reply({ok:true,data:{}});
      } else {
        reply({ok:false,code:"NOT_SUPPORTED"});
      }
    }, 25);
  }
};

})();
