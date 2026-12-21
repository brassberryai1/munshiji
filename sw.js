var CACHE = "munimji-1.205";
var FILES = ["./", "./index.html", "./data.js", "./drive.js", "./manifest.webmanifest",
             "./icon-192.png", "./icon-512.png", "./cover.jpg",
             "./splash-track.png", "./splash-fill.png"];
self.addEventListener("install", function(e){
  e.waitUntil(caches.open(CACHE).then(function(c){ return c.addAll(FILES); }).catch(function(){}));
  self.skipWaiting();
});
self.addEventListener("activate", function(e){
  e.waitUntil(caches.keys().then(function(keys){
    return Promise.all(keys.map(function(k){ if(k!==CACHE) return caches.delete(k); }));
  }));
  self.clients.claim();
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
      var copy = resp.clone();
      caches.open(CACHE).then(function(c){ c.put(e.request, copy); }).catch(function(){});
      return resp;
    }).catch(function(){
      return caches.match(e.request).then(function(r){ return r || caches.match("./index.html"); });
    })
  );
});
