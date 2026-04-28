"""
AI Service - T-shirt Design Compositor
Handles image upload, mockup generation, and design overlay
"""

import os
import uuid
import logging
from pathlib import Path

from fastapi import FastAPI, Request, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import FileResponse
from fastapi.staticfiles import StaticFiles
from pydantic import BaseModel

from services.compositor import TshirtCompositor
from services.storage import StorageService

# Configure logging
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

# App config
STORAGE_PATH = os.getenv("LOCAL_STORAGE_PATH", "./storage")
STORAGE_TYPE = os.getenv("STORAGE_TYPE", "local")
BASE_URL = os.getenv("BASE_URL", "http://localhost:8000")

# Ensure directories exist
Path(STORAGE_PATH).mkdir(parents=True, exist_ok=True)
Path(f"{STORAGE_PATH}/designs").mkdir(parents=True, exist_ok=True)
Path(f"{STORAGE_PATH}/outputs").mkdir(parents=True, exist_ok=True)

app = FastAPI(
    title="T-shirt AI Service",
    description="Image compositing service for T-shirt mockups",
    version="1.0.0",
)

app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# Serve static files
app.mount("/static", StaticFiles(directory=STORAGE_PATH), name="static")

# Initialize services
storage = StorageService(STORAGE_PATH, STORAGE_TYPE)
compositor = TshirtCompositor(STORAGE_PATH)


class GenerateRequest(BaseModel):
    tshirt_color: str
    tshirt_type: str
    design_image_url: str


class GenerateResponse(BaseModel):
    image_url: str
    error: str = ""


@app.get("/health")
async def health_check():
    return {"status": "ok", "service": "ai-service"}


@app.post("/upload")
async def upload_file(request: Request):
    """Handle raw file upload from Go backend"""
    filename = request.headers.get("X-Filename", f"designs/{uuid.uuid4()}.png")
    content_type = request.headers.get("Content-Type", "image/png")

    body = await request.body()
    if not body:
        raise HTTPException(status_code=400, detail="Empty file")

    # Validate it's an image
    if not content_type.startswith("image/"):
        raise HTTPException(status_code=400, detail="Invalid file type")

    # Save file
    filepath = os.path.join(STORAGE_PATH, filename)
    os.makedirs(os.path.dirname(filepath), exist_ok=True)

    with open(filepath, "wb") as f:
        f.write(body)

    image_url = f"{BASE_URL}/static/{filename}"
    logger.info(f"Uploaded file: {filepath} -> {image_url}")

    return {"image_url": image_url, "filename": filename}


@app.post("/generate", response_model=GenerateResponse)
async def generate_mockup(req: GenerateRequest):
    """Generate T-shirt mockup with design overlay"""
    try:
        logger.info(
            f"Generating mockup: color={req.tshirt_color}, "
            f"type={req.tshirt_type}, design={req.design_image_url}"
        )

        # Generate the composite image
        output_filename = f"outputs/{uuid.uuid4()}.png"
        output_path = os.path.join(STORAGE_PATH, output_filename)

        await compositor.generate(
            tshirt_color=req.tshirt_color,
            tshirt_type=req.tshirt_type,
            design_image_url=req.design_image_url,
            output_path=output_path,
        )

        image_url = f"{BASE_URL}/static/{output_filename}"
        logger.info(f"Generated mockup: {image_url}")

        return GenerateResponse(image_url=image_url)

    except Exception as e:
        logger.error(f"Generation failed: {str(e)}")
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/static/{path:path}")
async def serve_file(path: str):
    """Serve stored files"""
    filepath = os.path.join(STORAGE_PATH, path)
    if not os.path.exists(filepath):
        raise HTTPException(status_code=404, detail="File not found")
    return FileResponse(filepath)
