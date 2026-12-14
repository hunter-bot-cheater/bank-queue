# 报告截图裁剪：只保留与说明直接相关的区域，插入 Word 后图内文字不至于过小
import os

from PIL import Image

ROOT = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(ROOT, "shots")
DST = os.path.join(ROOT, "shots_fig")

# 左、上、宽、高，均按 1440x900 原始截图的像素计
BOX = {
    "s01-hall-guest.png": (184, 55, 1069, 590),
    "s02-history.png": (440, 335, 580, 215),
    "s03-ring.png": (180, 522, 620, 278),
    "s04-ticket.png": (840, 68, 425, 245),
    "s05-vip-insert.png": (600, 8, 660, 302),
    "s06-teller-call.png": (184, 80, 1069, 570),
    "s07-hall-busy.png": (184, 60, 1069, 590),
    "s08-teller-complete.png": (184, 80, 1069, 570),
    "s09-pause.png": (184, 80, 1069, 540),
    "s10-admin-capacity.png": (184, 245, 1069, 195),
    "s11b-delete-confirm.png": (330, 300, 900, 260),
    "s12-queue-full.png": (560, 8, 700, 320),
    "s13-no-permission.png": (184, 62, 1069, 240),
    "s14-register.png": (500, 55, 440, 670),
}


def main():
    os.makedirs(DST, exist_ok=True)
    for name, box in BOX.items():
        im = Image.open(os.path.join(SRC, name)).convert("RGB")
        l, t, w, h = box
        crop = im.crop((l, t, l + w, t + h))
        # 统一放大到两倍宽度，保证打印时线条不糊
        crop = crop.resize((crop.size[0] * 2, crop.size[1] * 2), Image.LANCZOS)
        crop.save(os.path.join(DST, name))
        print(name, crop.size)


if __name__ == "__main__":
    main()
