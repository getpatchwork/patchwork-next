/* Patchwork - automated patch tracking system
 * Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
 *
 * SPDX-License-Identifier: GPL-2.0-or-later */

"use strict";

document.addEventListener("DOMContentLoaded", _ => {
    document.querySelectorAll(".btn-copy")
        .forEach(el => el.addEventListener("click", ev => {
            let text = ev.target.getAttribute("data-clipboard-text");
            let item = new ClipboardItem({["text/plain"]: text});
            navigator.clipboard.write([item]);
        }));
    const pad = n => String(n).padStart(2, "0");
    document.querySelectorAll("time[data-local]").forEach(el => {
        const d = new Date(el.dateTime);
        el.title = el.textContent;
        if (el.dataset.local === "date") {
            el.textContent = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
        } else {
            el.textContent = d.toLocaleString(undefined, {
                year: "numeric", month: "short", day: "numeric",
                hour: "2-digit", minute: "2-digit", timeZoneName: "short",
            });
        }
    });
});
