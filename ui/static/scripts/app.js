// Small enhancements on top of htmx. The pages work without this file.

(function () {
  "use strict";

  // Service worker (PWA install and offline page).
  if ("serviceWorker" in navigator) {
    window.addEventListener("load", function () {
      navigator.serviceWorker.register("/sw.js");
    });
  }

  // Swap 422 responses, so the server can return a form with validation
  // errors (same rule as stdout.me htmx-event-listner.js).
  document.addEventListener("htmx:beforeSwap", function (evt) {
    if (evt.detail.xhr.status === 422) {
      evt.detail.shouldSwap = true;
      evt.detail.isError = false;
    }
  });

  // Upload progress: <progress data-upload-progress> inside the requesting form.
  document.addEventListener("htmx:xhr:loadstart", function (evt) {
    var bar = evt.target.querySelector("[data-upload-progress]");
    if (bar) { bar.value = 0; bar.hidden = false; }
  });
  document.addEventListener("htmx:xhr:progress", function (evt) {
    var bar = evt.target.querySelector("[data-upload-progress]");
    if (bar && evt.detail.lengthComputable) {
      bar.value = (evt.detail.loaded / evt.detail.total) * 100;
    }
  });

  // Image preview: <label data-preview> with an <input type=file> and an <img>.
  // File list:     <label data-filelist> with an <input type=file multiple> and a <ul>.
  document.addEventListener("change", function (evt) {
    var input = evt.target;
    if (input.type !== "file") return;

    var preview = input.closest("[data-preview]");
    if (preview) showPreview(preview, input.files[0]);

    var list = input.closest("[data-filelist]");
    if (list) showFiles(list.querySelector("ul"), input.files);
  });

  function showPreview(zone, file) {
    var img = zone.querySelector("img");
    if (!img) return;
    if (img.src) URL.revokeObjectURL(img.src);
    if (!file) {
      img.hidden = true;
      zone.classList.remove("has-preview");
      return;
    }
    img.src = URL.createObjectURL(file);
    img.hidden = false;
    zone.classList.add("has-preview");
  }

  function showFiles(ul, files) {
    if (!ul) return;
    ul.replaceChildren();
    Array.prototype.forEach.call(files, function (file) {
      var li = document.createElement("li");
      var name = document.createElement("span");
      var size = document.createElement("span");
      name.textContent = file.name;
      size.textContent = formatSize(file.size);
      li.append(name, size);
      ul.append(li);
    });
  }

  function formatSize(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + " KB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  // Remove toasts after their fade-out animation.
  document.addEventListener("animationend", function (evt) {
    if (evt.animationName === "toast-out") evt.target.remove();
  });
})();
