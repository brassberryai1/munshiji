/* 1.455: naya cache - phone theme fix aur entry key dono isi build me. */
var CACHE = "munimji-1.459";
var FILES = ["./", "./index.html", "./data.js", "./drive.js", "./manifest.webmanifest",
             "./icon-192.png", "./icon-512.png", "./cover.jpg", "./intro.webp",
             "./splash-track.png", "./splash-fill.png"];
self.addEventListener("install", function(e){
  e.waitUntil(caches.open(CACHE).then(function(c){ return c.addAll(FILES); }).catch(function(){}));
  // 1.208: naya worker turant le - purana intezaar nahi, warna page
  // agle kholne tak purana build dikhata rehta hai.
  self.skipWaiting();
});
// page se "abhi le lo" ka ishara
self.addEventListener("message", function(e){
  if(e && e.data && e.data.type === "skip"){ self.skipWaiting(); }
});
// 6:16pm: purana page (1.205) controllerchange sunta hi nahi, isliye use naye
// worker ko khud uthana padta hai: activate par har window client se poochho
// ki koi kaam adhoora hai kya, aur saaf ho to usko naye shell par le jao.
// Jo client jawab na de (purana page), use bhi le aate hain - warna wo phone
// kabhi aage na badhe.
function askCleanAndNavigate(client){
  return new Promise(function(resolve){
    var done = false, ch;
    function go(){
      if(done) return; done = true;
      try{ client.navigate(client.url); }catch(e){}
      resolve();
    }
    var timer = setTimeout(go, 900);
    try{
      ch = new MessageChannel();
      ch.port1.onmessage = function(ev){
        if(done) return;
        clearTimeout(timer); done = true;
        var dirty = !!(ev.data && ev.data.dirty);
        // kaam adhoora hai to chhedo mat - chip uska intezaar karega
        if(!dirty){ try{ client.navigate(client.url); }catch(e){} }
        resolve();
      };
      client.postMessage({type:"munimji-dirty?"}, [ch.port2]);
    }catch(e){ clearTimeout(timer); go(); }
  });
}
self.addEventListener("activate", function(e){
  e.waitUntil(
    caches.keys().then(function(keys){
      return Promise.all(keys.map(function(k){ if(k!==CACHE) return caches.delete(k); }));
    }).then(function(){
      return self.clients.claim();
    }).then(function(){
      return self.clients.matchAll({type:"window", includeUncontrolled:true});
    }).then(function(cs){
      return Promise.all((cs||[]).map(function(c){ return askCleanAndNavigate(c); }));
    }).catch(function(){})
  );
});
self.addEventListener("fetch", function(e){
  if(e.request.method !== "GET") return;
  var u = e.request.url;
  // Asli Tally ka data kabhi cache me nahi. Sirf app ke apne files.
  if(u.indexOf("/api/") !== -1) return;
  // data.enc: locked books, hamesha taaza chahiye.
  if(u.indexOf("data.enc") !== -1) return;
  // Firebase auth aur Firestore calls kabhi cache me nahi - warna sign-in
  // purane jawab par atak sakta hai.
  if(u.indexOf("googleapis.com") !== -1) return;
  if(u.indexOf("gstatic.com") !== -1) return;
  if(u.indexOf("firebaseio.com") !== -1) return;
  if(u.indexOf("identitytoolkit") !== -1) return;
  if(u.indexOf("securetoken") !== -1) return;
  e.respondWith(
    fetch(e.request).then(function(resp){
      // 1.383: sirf asli jawab cache karo. 401/404/500 ko cache karna hi wo
      // galti thi jisse purana khaali jawab phone par chipak jaata tha.
      if(resp && resp.ok){
        var copy = resp.clone();
        caches.open(CACHE).then(function(c){ c.put(e.request, copy); }).catch(function(){});
      }
      return resp;
    }).catch(function(){
      return caches.match(e.request).then(function(r){ return r || caches.match("./index.html"); });
    })
  );
});
