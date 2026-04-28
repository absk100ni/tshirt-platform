"""
T-shirt Mockup Compositor — Enhanced Version
Generates high-quality T-shirt mockup images with user designs overlaid.
Supports both local rendering and AI-enhanced generation via Replicate API.
"""

import os
import logging
import math
from io import BytesIO
from pathlib import Path

import httpx
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageEnhance, ImageFont

logger = logging.getLogger(__name__)

# T-shirt color mapping with fabric-like tones
COLOR_MAP = {
    "black": (25, 25, 28),
    "white": (248, 248, 245),
    "navy": (22, 33, 62),
}

# Background colors that complement T-shirt colors
BG_MAP = {
    "black": (235, 235, 240),
    "white": (220, 220, 225),
    "navy": (230, 232, 238),
}

MOCKUP_WIDTH = 800
MOCKUP_HEIGHT = 1000

# Design placement areas — centered on chest
DESIGN_AREA = {
    "round-neck": {"x": 235, "y": 290, "w": 330, "h": 330},
    "oversized": {"x": 210, "y": 310, "w": 380, "h": 380},
}


class TshirtCompositor:
    """Generates high-quality T-shirt mockup images with design overlay"""

    def __init__(self, storage_path: str):
        self.storage_path = storage_path
        self.replicate_token = os.getenv("REPLICATE_API_TOKEN", "")

    async def generate(
        self,
        tshirt_color: str,
        tshirt_type: str,
        design_image_url: str,
        output_path: str,
    ) -> str:
        """Generate a T-shirt mockup with design overlay"""

        color_key = tshirt_color.lower().strip()
        type_key = tshirt_type.lower().strip().replace(" ", "-")
        if type_key not in DESIGN_AREA:
            type_key = "round-neck"

        # Load design image
        design_img = await self._load_image(design_image_url)

        # 1. Try FREE Pollinations.ai first (no API key needed!)
        try:
            result = await self._generate_with_pollinations(color_key, type_key, design_img, output_path)
            if result:
                logger.info("✅ Used Pollinations.ai (free) for mockup generation")
                return result
        except Exception as e:
            logger.warning(f"Pollinations failed: {e}")

        # 2. Try Replicate if token available
        if self.replicate_token:
            try:
                result = await self._generate_with_ai(color_key, type_key, design_img, output_path)
                if result:
                    logger.info("✅ Used Replicate for mockup generation")
                    return result
            except Exception as e:
                logger.warning(f"Replicate failed: {e}")

        # 3. Fallback: high-quality local rendering
        logger.info("Using local renderer for mockup generation")
        mockup = self._create_realistic_mockup(color_key, type_key)
        result = self._overlay_design_realistic(mockup, design_img, type_key, color_key)

        os.makedirs(os.path.dirname(output_path), exist_ok=True)
        result.save(output_path, "PNG", optimize=True, quality=95)
        logger.info(f"Saved mockup to {output_path}")
        return output_path

    # ==================== LOCAL HIGH-QUALITY RENDERING ====================

    def _create_realistic_mockup(self, color: str, tshirt_type: str) -> Image.Image:
        """Create a high-quality T-shirt mockup with shadows, gradients and depth"""

        bg_color = BG_MAP.get(color, (235, 235, 240))
        rgb = COLOR_MAP.get(color, (25, 25, 28))

        # Create background with subtle gradient
        img = self._create_gradient_background(MOCKUP_WIDTH, MOCKUP_HEIGHT, bg_color)

        # Draw T-shirt with realistic shading
        if tshirt_type == "oversized":
            self._draw_realistic_oversized(img, rgb)
        else:
            self._draw_realistic_round_neck(img, rgb)

        return img

    def _create_gradient_background(self, w: int, h: int, base_color: tuple) -> Image.Image:
        """Create a subtle radial gradient background"""
        img = Image.new("RGBA", (w, h), (*base_color, 255))
        draw = ImageDraw.Draw(img)

        # Subtle vignette effect
        cx, cy = w // 2, h // 2
        max_dist = math.sqrt(cx**2 + cy**2)
        for r in range(int(max_dist), 0, -4):
            factor = 1 - (r / max_dist) * 0.15
            c = tuple(int(v * factor) for v in base_color)
            draw.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(*c, 255))

        return img

    def _draw_realistic_round_neck(self, img: Image.Image, color: tuple):
        """Draw a realistic round neck T-shirt with shading and folds"""
        tshirt_layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
        draw = ImageDraw.Draw(tshirt_layer)
        tc = (*color, 255)

        # Main body shape
        body = [
            (205, 185), (165, 200), (100, 340), (145, 365),
            (185, 255), (185, 790), (615, 790), (615, 255),
            (655, 365), (700, 340), (635, 200), (595, 185),
        ]
        draw.polygon(body, fill=tc)

        # Neckline - round
        self._draw_neckline(draw, color, "round", 400, 170, 85, 40)

        # Add shoulder seams
        seam_color = self._adjust_brightness(color, -20)
        draw.line([(205, 185), (330, 188)], fill=(*seam_color, 120), width=2)
        draw.line([(470, 188), (595, 185)], fill=(*seam_color, 120), width=2)

        # Add center fold line (subtle)
        for y in range(230, 790, 3):
            alpha = 15 + int(10 * math.sin(y * 0.02))
            draw.line([(400, y), (400, y + 1)], fill=(*seam_color, alpha), width=1)

        # Add hem at bottom
        draw.rectangle([(185, 780), (615, 790)], fill=(*self._adjust_brightness(color, -15), 200))

        # Add sleeve hems
        draw.line([(100, 340), (145, 365)], fill=(*self._adjust_brightness(color, -15), 180), width=3)
        draw.line([(655, 365), (700, 340)], fill=(*self._adjust_brightness(color, -15), 180), width=3)

        # Composite onto main image
        img.paste(tshirt_layer, (0, 0), tshirt_layer)

        # Add fabric texture and lighting
        self._add_fabric_texture(img, body, color)
        self._add_lighting(img, body, color)

    def _draw_realistic_oversized(self, img: Image.Image, color: tuple):
        """Draw a realistic oversized T-shirt"""
        tshirt_layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
        draw = ImageDraw.Draw(tshirt_layer)
        tc = (*color, 255)

        # Wider, boxier body for oversized
        body = [
            (185, 185), (130, 205), (50, 375), (110, 400),
            (155, 275), (155, 840), (645, 840), (645, 275),
            (690, 400), (750, 375), (670, 205), (615, 185),
        ]
        draw.polygon(body, fill=tc)

        # Wider neckline for oversized
        self._draw_neckline(draw, color, "round", 400, 168, 100, 45)

        # Shoulder seams
        seam_color = self._adjust_brightness(color, -20)
        draw.line([(185, 185), (320, 188)], fill=(*seam_color, 100), width=2)
        draw.line([(480, 188), (615, 185)], fill=(*seam_color, 100), width=2)

        # Center fold
        for y in range(230, 840, 3):
            alpha = 12 + int(8 * math.sin(y * 0.015))
            draw.line([(400, y), (400, y + 1)], fill=(*seam_color, alpha), width=1)

        # Hem
        draw.rectangle([(155, 830), (645, 840)], fill=(*self._adjust_brightness(color, -15), 200))

        # Sleeve hems
        draw.line([(50, 375), (110, 400)], fill=(*self._adjust_brightness(color, -15), 180), width=3)
        draw.line([(690, 400), (750, 375)], fill=(*self._adjust_brightness(color, -15), 180), width=3)

        img.paste(tshirt_layer, (0, 0), tshirt_layer)

        self._add_fabric_texture(img, body, color)
        self._add_lighting(img, body, color)

    def _draw_neckline(self, draw: ImageDraw.Draw, color: tuple, style: str,
                       cx: int, cy: int, rx: int, ry: int):
        """Draw a realistic neckline with depth"""
        bg = (235, 235, 240)

        # Outer neckline
        draw.ellipse([cx - rx, cy - ry, cx + rx, cy + ry], fill=(*bg, 255))

        # Inner shadow ring
        inner_rx, inner_ry = rx - 8, ry - 6
        shadow = self._adjust_brightness(color, -35)
        draw.ellipse(
            [cx - inner_rx, cy - inner_ry, cx + inner_rx, cy + inner_ry],
            fill=(*shadow, 200),
        )

        # Ribbing effect on collar
        rib_color = self._adjust_brightness(color, -10)
        for angle in range(0, 360, 8):
            rad = math.radians(angle)
            x1 = cx + int((rx - 2) * math.cos(rad))
            y1 = cy + int((ry - 2) * math.sin(rad))
            x2 = cx + int((rx + 3) * math.cos(rad))
            y2 = cy + int((ry + 3) * math.sin(rad))
            draw.line([(x1, y1), (x2, y2)], fill=(*rib_color, 80), width=1)

    def _add_fabric_texture(self, img: Image.Image, polygon: list, color: tuple):
        """Add subtle fabric texture using noise"""
        overlay = Image.new("RGBA", img.size, (0, 0, 0, 0))

        # Create noise pattern
        np_img = np.array(img)
        noise = np.random.randint(-8, 8, (img.height, img.width), dtype=np.int16)

        # Apply very subtle noise only in T-shirt area
        mask = Image.new("L", img.size, 0)
        mask_draw = ImageDraw.Draw(mask)
        mask_draw.polygon(polygon, fill=255)
        mask_array = np.array(mask)

        for c in range(3):
            channel = np_img[:, :, c].astype(np.int16)
            channel += noise * (mask_array > 0).astype(np.int16) // 3
            np_img[:, :, c] = np.clip(channel, 0, 255).astype(np.uint8)

        result = Image.fromarray(np_img)
        img.paste(result, (0, 0))

    def _add_lighting(self, img: Image.Image, polygon: list, color: tuple):
        """Add realistic lighting with highlights and shadows"""
        lighting = Image.new("RGBA", img.size, (0, 0, 0, 0))
        draw = ImageDraw.Draw(lighting)

        # Left side shadow (light from top-right)
        for i in range(40):
            alpha = max(0, 25 - i)
            draw.line([(185 + i, 250), (185 + i, 780)], fill=(0, 0, 0, alpha))

        # Right side highlight
        for i in range(30):
            alpha = max(0, 15 - i)
            draw.line([(615 - i, 250), (615 - i, 780)], fill=(255, 255, 255, alpha))

        # Top shoulder highlights
        draw.ellipse([350, 180, 450, 220], fill=(255, 255, 255, 12))

        # Subtle fold shadows
        fold_positions = [300, 350, 450, 500]
        for fx in fold_positions:
            for y in range(300, 750, 1):
                wave = int(3 * math.sin(y * 0.03 + fx * 0.1))
                alpha = int(6 * abs(math.sin(y * 0.01)))
                draw.point((fx + wave, y), fill=(0, 0, 0, alpha))

        img.paste(lighting, (0, 0), lighting)

    def _overlay_design_realistic(
        self, mockup: Image.Image, design: Image.Image, tshirt_type: str, color: str
    ) -> Image.Image:
        """Overlay design with perspective, blending, and fabric integration"""
        area = DESIGN_AREA.get(tshirt_type, DESIGN_AREA["round-neck"])

        # Resize design maintaining aspect ratio
        design_resized = self._resize_contain(design, area["w"], area["h"])

        # Center the design in the area
        dx = area["x"] + (area["w"] - design_resized.width) // 2
        dy = area["y"] + (area["h"] - design_resized.height) // 2

        # Apply slight perspective warp for realism
        design_warped = self._apply_perspective(design_resized)

        # Blend design with T-shirt color for fabric effect
        design_blended = self._blend_with_fabric(design_warped, color)

        result = mockup.copy()

        # Paste with alpha
        if design_blended.mode == "RGBA":
            result.paste(design_blended, (dx, dy), design_blended)
        else:
            result.paste(design_blended, (dx, dy))

        # Add fabric overlay on design area
        self._add_design_fabric_effect(result, dx, dy, design_resized.width, design_resized.height)

        # Add drop shadow behind the whole T-shirt
        result = self._add_drop_shadow(result)

        return result

    def _resize_contain(self, img: Image.Image, max_w: int, max_h: int) -> Image.Image:
        """Resize image to fit within bounds while maintaining aspect ratio"""
        ratio = min(max_w / img.width, max_h / img.height)
        new_w = int(img.width * ratio)
        new_h = int(img.height * ratio)
        return img.resize((new_w, new_h), Image.Resampling.LANCZOS)

    def _apply_perspective(self, img: Image.Image) -> Image.Image:
        """Apply subtle perspective transformation for chest curvature"""
        w, h = img.size
        # Very subtle trapezoid transformation
        coeffs = [
            1.0, 0.01, -2,   # top slightly narrower
            0.0, 1.0, 0,
            0.00003, 0.0,     # subtle perspective
        ]
        try:
            return img.transform((w, h), Image.PERSPECTIVE, coeffs, Image.Resampling.BICUBIC)
        except Exception:
            return img  # Fall back if transform fails

    def _blend_with_fabric(self, design: Image.Image, color: str) -> Image.Image:
        """Blend design with T-shirt fabric for print-on-fabric look"""
        if design.mode != "RGBA":
            design = design.convert("RGBA")

        # For dark T-shirts, slightly brighten the design
        # For light T-shirts, slightly darken
        rgb = COLOR_MAP.get(color, (25, 25, 28))
        brightness = sum(rgb) / 3

        enhancer = ImageEnhance.Brightness(design)
        if brightness < 100:
            # Dark shirt - boost design brightness slightly
            design = enhancer.enhance(1.05)
        else:
            # Light shirt - slightly reduce
            design = enhancer.enhance(0.95)

        # Reduce saturation slightly for print look
        enhancer = ImageEnhance.Color(design)
        design = enhancer.enhance(0.9)

        # Add very subtle contrast
        enhancer = ImageEnhance.Contrast(design)
        design = enhancer.enhance(1.05)

        return design

    def _add_design_fabric_effect(self, img: Image.Image, x: int, y: int, w: int, h: int):
        """Add fabric texture overlay on the design area"""
        overlay = Image.new("RGBA", img.size, (0, 0, 0, 0))
        draw = ImageDraw.Draw(overlay)

        # Horizontal thread lines
        for ly in range(y, y + h, 3):
            alpha = 4 + int(3 * abs(math.sin(ly * 0.05)))
            draw.line([(x, ly), (x + w, ly)], fill=(0, 0, 0, alpha), width=1)

        # Vertical thread lines (less visible)
        for lx in range(x, x + w, 4):
            alpha = 2 + int(2 * abs(math.sin(lx * 0.04)))
            draw.line([(lx, y), (lx, y + h)], fill=(0, 0, 0, alpha), width=1)

        # Subtle curvature shadow in center
        for i in range(15):
            alpha = max(0, 8 - i)
            cx = x + w // 2
            draw.line([(cx - i, y), (cx - i, y + h)], fill=(0, 0, 0, alpha))
            draw.line([(cx + i, y), (cx + i, y + h)], fill=(0, 0, 0, alpha))

        img.paste(overlay, (0, 0), overlay)

    def _add_drop_shadow(self, img: Image.Image) -> Image.Image:
        """Add a subtle drop shadow behind the T-shirt"""
        # Create shadow layer
        shadow = Image.new("RGBA", img.size, (0, 0, 0, 0))

        # Get non-transparent pixels as shadow mask
        if img.mode == "RGBA":
            alpha = img.split()[3]
            # Shift shadow down and right
            shadow_mask = Image.new("L", img.size, 0)
            shadow_mask.paste(alpha, (6, 8))
            shadow_mask = shadow_mask.filter(ImageFilter.GaussianBlur(radius=12))

            shadow_layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
            shadow_pixels = shadow_layer.load()
            mask_pixels = shadow_mask.load()

            for py in range(img.height):
                for px in range(img.width):
                    a = mask_pixels[px, py]
                    if a > 0:
                        shadow_pixels[px, py] = (0, 0, 0, min(a // 4, 40))

            # Composite: background → shadow → t-shirt
            bg = self._create_gradient_background(img.width, img.height, (235, 235, 240))
            bg.paste(shadow_layer, (0, 0), shadow_layer)
            bg.paste(img, (0, 0), img)
            return bg

        return img

    # ==================== FREE AI GENERATION (Pollinations.ai) ====================

    async def _analyze_design(self, design: Image.Image) -> str:
        """Analyze the uploaded design using free Pollinations AI vision to describe it in detail"""
        import base64

        # Convert image to base64 for vision API
        buffer = BytesIO()
        thumb = design.copy()
        thumb.thumbnail((512, 512))
        if thumb.mode == "RGBA":
            bg = Image.new("RGB", thumb.size, (255, 255, 255))
            bg.paste(thumb, mask=thumb.split()[3])
            thumb = bg
        thumb.save(buffer, format="JPEG", quality=85)
        img_b64 = base64.b64encode(buffer.getvalue()).decode()

        try:
            async with httpx.AsyncClient(timeout=45.0) as client:
                resp = await client.post(
                    "https://text.pollinations.ai/",
                    json={
                        "messages": [
                            {
                                "role": "system",
                                "content": "You are an expert T-shirt graphic designer. When given an image, you describe it precisely so another AI can recreate it as a T-shirt print design. Be extremely detailed about: exact subject matter, art style (vector/illustration/photographic/cartoon/abstract/graffiti/vintage/minimalist), specific colors used, composition, any text or typography, mood/vibe (streetwear/cute/edgy/professional/retro/GenZ). Your description must be vivid enough that someone could recreate the design faithfully."
                            },
                            {
                                "role": "user",
                                "content": [
                                    {
                                        "type": "text",
                                        "text": "Analyze this design that a user wants printed on a T-shirt. Describe it in vivid detail (4-5 sentences). Include: exact subject, art style, color palette, composition, mood/aesthetic, and how it should look when printed on a T-shirt. Make it sound like a cool streetwear/fashion design description."
                                    },
                                    {
                                        "type": "image_url",
                                        "image_url": {"url": f"data:image/jpeg;base64,{img_b64}"}
                                    }
                                ]
                            }
                        ],
                        "model": "openai",
                        "jsonMode": False
                    },
                    headers={"User-Agent": "PrintMyTee/1.0"},
                )
                if resp.status_code == 200:
                    description = resp.text.strip()
                    if description.startswith('"'):
                        description = description.strip('"')
                    logger.info(f"🔍 Design analysis: {description[:150]}...")
                    return description
        except Exception as e:
            logger.warning(f"Design analysis failed: {e}")

        # Fallback: basic color analysis
        return self._analyze_design_colors(design)

    def _analyze_design_colors(self, design: Image.Image) -> str:
        """Fallback: analyze dominant colors and basic features"""
        small = design.resize((50, 50)).convert("RGB")
        pixels = list(small.getdata())

        # Get dominant colors
        from collections import Counter
        color_counts = Counter()
        for r, g, b in pixels:
            # Bucket colors
            if r > 200 and g > 200 and b > 200:
                color_counts["white"] += 1
            elif r < 50 and g < 50 and b < 50:
                color_counts["black"] += 1
            elif r > g and r > b:
                color_counts["red/warm tones"] += 1
            elif g > r and g > b:
                color_counts["green/nature tones"] += 1
            elif b > r and b > g:
                color_counts["blue/cool tones"] += 1
            else:
                color_counts["mixed colors"] += 1

        top_colors = [c for c, _ in color_counts.most_common(3)]
        return f"artistic design featuring {', '.join(top_colors)}, creative graphic art"

    async def _generate_with_pollinations(
        self, color: str, tshirt_type: str, design: Image.Image, output_path: str
    ) -> str | None:
        """Use Pollinations.ai (FREE) to generate a T-shirt with the design integrated naturally"""
        import urllib.parse
        import random

        # Step 1: Analyze the uploaded design
        design_description = await self._analyze_design(design)
        logger.info(f"📝 Design description: {design_description}")

        # Step 2: Build a prompt that tells AI to CREATE a T-shirt with this design
        prompt = self._build_integrated_prompt(color, tshirt_type, design_description)
        logger.info(f"🎨 Final prompt: {prompt}")

        encoded_prompt = urllib.parse.quote(prompt)
        seed = random.randint(1, 999999)
        url = (
            f"https://image.pollinations.ai/prompt/{encoded_prompt}"
            f"?width=768&height=1024&nologo=true&seed={seed}"
        )

        try:
            async with httpx.AsyncClient(timeout=90.0, follow_redirects=True) as client:
                logger.info("🖼️ Generating AI mockup from Pollinations.ai...")
                resp = await client.get(url, headers={"User-Agent": "PrintMyTee/1.0"})

                if resp.status_code != 200:
                    logger.error(f"Pollinations returned {resp.status_code}")
                    return None

                content_type = resp.headers.get("content-type", "")
                if "image" not in content_type:
                    logger.error(f"Pollinations returned non-image: {content_type}")
                    return None

                # Load the AI-generated T-shirt (design already integrated!)
                ai_mockup = Image.open(BytesIO(resp.content)).convert("RGBA")
                ai_mockup = ai_mockup.resize((MOCKUP_WIDTH, MOCKUP_HEIGHT), Image.Resampling.LANCZOS)
                logger.info(f"✅ AI mockup received: {ai_mockup.size}")

                os.makedirs(os.path.dirname(output_path), exist_ok=True)
                ai_mockup.save(output_path, "PNG", quality=95)
                logger.info(f"✅ Pollinations mockup saved: {output_path}")
                return output_path

        except httpx.TimeoutException:
            logger.warning("Pollinations.ai timed out (>90s)")
            return None
        except Exception as e:
            logger.error(f"Pollinations error: {e}")
            return None

    def _build_integrated_prompt(self, color: str, tshirt_type: str, design_description: str) -> str:
        """Build prompt that tells AI to create a T-shirt WITH the design integrated"""

        color_desc = {
            "black": "black",
            "white": "white", 
            "navy": "dark navy blue",
        }.get(color, color)

        type_desc = {
            "round-neck": "classic round neck regular fit",
            "oversized": "oversized loose fit with dropped shoulders",
        }.get(tshirt_type, "round neck")

        prompt = (
            f"Professional e-commerce product photo of a {color_desc} cotton {type_desc} T-shirt "
            f"with a stunning printed design on the front chest area. "
            f"The print design shows: {design_description}. "
            f"The design is professionally screen-printed on the fabric, "
            f"looking natural and integrated into the T-shirt material. "
            f"T-shirt is laid flat on a clean light gray background, "
            f"studio lighting, soft shadows, high-end fashion product photography, "
            f"the printed artwork looks vibrant and sharp on the {color_desc} fabric, "
            f"8k photorealistic, commercial product catalog style, centered composition"
        )

        return prompt

    # ==================== AI-ENHANCED GENERATION (Replicate) ====================

    async def _generate_with_ai(
        self, color: str, tshirt_type: str, design: Image.Image, output_path: str
    ) -> str | None:
        """Use Replicate API to generate a photorealistic T-shirt mockup"""

        prompt = self._build_ai_prompt(color, tshirt_type)
        logger.info(f"AI prompt: {prompt}")

        # Save design temporarily for upload
        temp_design = os.path.join(self.storage_path, "temp_design.png")
        design.save(temp_design, "PNG")

        try:
            async with httpx.AsyncClient(timeout=120.0) as client:
                # Create prediction on Replicate
                resp = await client.post(
                    "https://api.replicate.com/v1/predictions",
                    headers={
                        "Authorization": f"Token {self.replicate_token}",
                        "Content-Type": "application/json",
                    },
                    json={
                        "version": "stability-ai/sdxl:7762fd07cf82c948538e41f63f77d685e02b063e37e496e96eefd46c929f9bdc",
                        "input": {
                            "prompt": prompt,
                            "negative_prompt": "deformed, ugly, bad anatomy, blurry, low quality, watermark, text, logo, distorted fabric, wrinkled paper",
                            "width": 768,
                            "height": 1024,
                            "num_inference_steps": 30,
                            "guidance_scale": 7.5,
                        },
                    },
                )
                resp.raise_for_status()
                prediction = resp.json()

                # Poll for result
                pred_url = prediction.get("urls", {}).get("get")
                if not pred_url:
                    return None

                for _ in range(60):
                    import asyncio
                    await asyncio.sleep(2)
                    status_resp = await client.get(
                        pred_url,
                        headers={"Authorization": f"Token {self.replicate_token}"},
                    )
                    result = status_resp.json()

                    if result["status"] == "succeeded":
                        output_url = result["output"][0] if result.get("output") else None
                        if output_url:
                            # Download and overlay design
                            img_resp = await client.get(output_url)
                            ai_mockup = Image.open(BytesIO(img_resp.content)).convert("RGBA")
                            ai_mockup = ai_mockup.resize((MOCKUP_WIDTH, MOCKUP_HEIGHT), Image.Resampling.LANCZOS)

                            # Overlay the actual design onto AI-generated mockup
                            area = DESIGN_AREA.get(tshirt_type, DESIGN_AREA["round-neck"])
                            design_resized = self._resize_contain(design, area["w"], area["h"])
                            dx = area["x"] + (area["w"] - design_resized.width) // 2
                            dy = area["y"] + (area["h"] - design_resized.height) // 2

                            if design_resized.mode == "RGBA":
                                ai_mockup.paste(design_resized, (dx, dy), design_resized)
                            else:
                                ai_mockup.paste(design_resized, (dx, dy))

                            os.makedirs(os.path.dirname(output_path), exist_ok=True)
                            ai_mockup.save(output_path, "PNG", quality=95)
                            return output_path

                    elif result["status"] == "failed":
                        logger.error(f"AI generation failed: {result.get('error')}")
                        return None

        except Exception as e:
            logger.error(f"Replicate API error: {e}")
            return None

        return None

    def _build_ai_prompt(self, color: str, tshirt_type: str) -> str:
        """Build a detailed, optimized prompt for AI image generation"""

        color_desc = {
            "black": "jet black, deep charcoal black",
            "white": "crisp clean white, pure white",
            "navy": "deep navy blue, dark ocean blue",
        }.get(color, color)

        type_desc = {
            "round-neck": "classic round crew neck, regular fit",
            "oversized": "trendy oversized loose fit, dropped shoulders, boxy silhouette",
        }.get(tshirt_type, "round neck")

        prompt = (
            f"Professional product photography of a {color_desc} cotton T-shirt, "
            f"{type_desc}, laid flat on a clean minimal light gray background, "
            f"studio lighting, soft shadows, high-end e-commerce product shot, "
            f"blank plain T-shirt with smooth fabric, no wrinkles, "
            f"front view, centered composition, "
            f"premium quality cotton material texture visible, "
            f"8k resolution, photorealistic, commercial photography, "
            f"clean minimalist aesthetic, fashion product catalog style"
        )

        return prompt

    # ==================== UTILITIES ====================

    async def _load_image(self, image_url: str) -> Image.Image:
        """Load image from URL or local path"""
        if image_url.startswith(("http://", "https://")):
            if "/static/" in image_url:
                local_path = image_url.split("/static/")[-1]
                full_path = os.path.join(self.storage_path, local_path)
                if os.path.exists(full_path):
                    return Image.open(full_path).convert("RGBA")

            async with httpx.AsyncClient(timeout=30.0) as client:
                response = await client.get(image_url)
                response.raise_for_status()
                return Image.open(BytesIO(response.content)).convert("RGBA")
        else:
            return Image.open(image_url).convert("RGBA")

    @staticmethod
    def _adjust_brightness(color: tuple, amount: int) -> tuple:
        """Adjust color brightness"""
        return tuple(max(0, min(255, c + amount)) for c in color)
