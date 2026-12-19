// Small enhancements on top of htmx. The pages work without this file.

(function () {
  "use strict";

  // Service worker (PWA install and offline page).
  if ("serviceWorker" in navigator) {
    window.addEventListener("load", function () {
      navigator.serviceWorker.register("/sw.js");
    });
  }

  // Never run an inline script of a swapped page. The pages have none, but the
  // Air proxy (port 8090) adds a live reload script to each page. With hx-boost, each
  // click ran it again and opened one more SSE connection. After 6 connections the
  // browser had no free connection to the server, and every request waited forever.
  if (window.htmx) { htmx.config.allowScriptTags = false; }

  // A table row with data-row-link opens its first link when you click anywhere in the row.
  // The link itself works without this file. A click on another link or a field is left alone.
  document.addEventListener("click", function (evt) {
    var row = evt.target.closest("tr[data-row-link]");
    if (!row || evt.target.closest("a, button, input, select, textarea, label")) return;
    var link = row.querySelector("a[href]");
    if (link) link.click();
  });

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
  // File list:     <label data-filelist> with an <input type=file multiple> and an <ol>.
  document.addEventListener("change", function (evt) {
    var input = evt.target;
    if (input.type !== "file") return;

    var preview = input.closest("[data-preview]");
    if (preview) showPreview(preview, input.files[0]);

    var list = input.closest("[data-filelist]");
    if (list) addFiles(list, input);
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

  // A new pick in a file input replaces the files of the last pick. A business
  // card is often picked one side at a time, so the list keeps every file that
  // was picked, in order, and writes them back to the input for the submit.
  var picked = new WeakMap();

  function addFiles(zone, input) {
    var transfer = picked.get(input) || new DataTransfer();
    Array.prototype.forEach.call(input.files, function (file) {
      var known = Array.prototype.some.call(transfer.files, function (old) {
        return old.name === file.name && old.size === file.size && old.lastModified === file.lastModified;
      });
      if (!known) transfer.items.add(file);
    });
    picked.set(input, transfer);
    input.files = transfer.files;
    showFiles(zone, input);
  }

  // The remove button of a file in the list. A button in a label does not open the picker.
  document.addEventListener("click", function (evt) {
    var button = evt.target.closest("[data-file-remove]");
    if (!button) return;

    evt.preventDefault();
    var zone = button.closest("[data-filelist]");
    var input = zone.querySelector("input[type=file]");
    var transfer = picked.get(input);
    transfer.items.remove(Number(button.dataset.fileRemove));
    input.files = transfer.files;
    showFiles(zone, input);
  });

  function showFiles(zone, input) {
    var list = zone.querySelector("ol");
    if (!list) return;
    list.replaceChildren();
    Array.prototype.forEach.call(input.files, function (file, index) {
      var item = document.createElement("li");
      var name = document.createElement("span");
      var size = document.createElement("span");
      var remove = document.createElement("button");
      name.className = "attach__name";
      name.textContent = file.name;
      name.title = file.name;
      size.className = "attach__size";
      size.textContent = formatSize(file.size);
      remove.type = "button";
      remove.className = "attach__remove";
      remove.dataset.fileRemove = index;
      remove.setAttribute("aria-label", "Remove " + file.name);
      remove.textContent = "\u00d7";
      item.append(name, size, remove);
      list.append(item);
    });
  }

  function formatSize(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return Math.round(bytes / 1024) + " KB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  // Toast from the HX-Trigger header: {"toast": {"kind": ..., "message": ...}}.
  // htmx drops the body of a response with HX-Location, so a save sends
  // its toast here. The markup is the same as "toast-item" in toast.html.
  var toastKinds = ["success", "error", "info"];
  document.addEventListener("toast", function (evt) {
    var toasts = document.getElementById("toasts");
    if (!toasts || toastKinds.indexOf(evt.detail.kind) === -1) return;

    var toast = document.createElement("div");
    toast.className = "toast toast--" + evt.detail.kind;
    toast.setAttribute("role", "status");
    toast.textContent = evt.detail.message;
    toasts.append(toast);
  });

  // Remove toasts after their fade-out animation.
  document.addEventListener("animationend", function (evt) {
    if (evt.animationName === "toast-out") evt.target.remove();
  });
})();
