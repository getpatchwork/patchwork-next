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
});
