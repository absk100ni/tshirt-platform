"""
Storage Service - handles local and S3 file storage
"""

import os
import logging
from pathlib import Path

logger = logging.getLogger(__name__)


class StorageService:
    """Manages file storage (local or S3)"""

    def __init__(self, storage_path: str, storage_type: str = "local"):
        self.storage_path = storage_path
        self.storage_type = storage_type
        Path(storage_path).mkdir(parents=True, exist_ok=True)

        if storage_type == "s3":
            self._init_s3()

    def _init_s3(self):
        """Initialize S3 client"""
        try:
            import boto3
            self.s3_client = boto3.client(
                "s3",
                region_name=os.getenv("S3_REGION", "ap-south-1"),
            )
            self.s3_bucket = os.getenv("S3_BUCKET", "tshirt-designs")
            logger.info(f"S3 storage initialized: {self.s3_bucket}")
        except Exception as e:
            logger.warning(f"S3 init failed, falling back to local: {e}")
            self.storage_type = "local"

    def save_file(self, data: bytes, filename: str) -> str:
        """Save file and return the path/URL"""
        if self.storage_type == "s3":
            return self._save_to_s3(data, filename)
        return self._save_local(data, filename)

    def _save_local(self, data: bytes, filename: str) -> str:
        """Save file to local storage"""
        filepath = os.path.join(self.storage_path, filename)
        os.makedirs(os.path.dirname(filepath), exist_ok=True)
        with open(filepath, "wb") as f:
            f.write(data)
        logger.info(f"Saved locally: {filepath}")
        return filepath

    def _save_to_s3(self, data: bytes, filename: str) -> str:
        """Save file to S3"""
        try:
            self.s3_client.put_object(
                Bucket=self.s3_bucket,
                Key=filename,
                Body=data,
                ContentType="image/png",
            )
            url = f"https://{self.s3_bucket}.s3.amazonaws.com/{filename}"
            logger.info(f"Saved to S3: {url}")
            return url
        except Exception as e:
            logger.error(f"S3 upload failed: {e}")
            return self._save_local(data, filename)

    def get_file_path(self, filename: str) -> str:
        """Get full path for a file"""
        return os.path.join(self.storage_path, filename)

    def file_exists(self, filename: str) -> bool:
        """Check if file exists"""
        return os.path.exists(os.path.join(self.storage_path, filename))
