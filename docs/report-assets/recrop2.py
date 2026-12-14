# 报告截图裁剪（重拍版）：只保留说明直接相关的区域，插入 Word 前统一放大两倍
import os

from PIL import Image

ROOT = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(ROOT, "shots2")
DST = os.path.join(ROOT, "shots_fig")

# 左、上、宽、高，均按 1440x900 原始截图的像素计
BOX = {
    "s01-hall-guest.png": (182, 57, 1075, 570),
    "s02-history.png": (445, 335, 560, 225),
    "s03-ring.png": (185, 512, 440, 284),
    "s04-ticket.png": (840, 68, 425, 245),
    "s05-vip-insert.png": (596, 8, 690, 310),
    "s06-teller-call.png": (172, 62, 1100, 620),
    "s07-hall-busy.png": (182, 57, 1075, 570),
    "s08-teller-complete.png": (172, 62, 1100, 620),
    "s09-pause.png": (172, 62, 1100, 620),
    "s10-admin-capacity.png": (184, 270, 720, 172),
    "s11b-delete-confirm.png": (502, 383, 436, 136),
    "s12-queue-full.png": (560, 8, 700, 320),
    "s13-no-permission.png": (178, 68, 1085, 250),
    "s14-register.png": (500, 55, 440, 670),
}


def main():
    os.makedirs(DST, exist_ok=True)
    for name, box in BOX.items():
        im = Image.open(os.path.join(SRC, name)).convert("RGB")
        left, top, width, height = box
        crop = im.crop((left, top, left + width, top + height))
        # 统一放大到两倍宽度，保证打印时线条不糊
        crop = crop.resize((crop.size[0] * 2, crop.size[1] * 2), Image.LANCZOS)
        crop.save(os.path.join(DST, name))
        print(name, crop.size)


if __name__ == "__main__":
    main()
