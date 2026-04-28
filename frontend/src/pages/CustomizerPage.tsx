import { useState, useEffect, useCallback, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { Upload, Sparkles, Check, Loader2, AlertCircle, ShoppingCart } from 'lucide-react';
import toast from 'react-hot-toast';
import { uploadDesign, generatePreview, getJob, getTshirtConfig } from '../services/api';
import { useStore } from '../store/useStore';

export default function CustomizerPage() {
  const navigate = useNavigate();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const {
    config, setConfig, user, updateCredits,
    selectedColor, selectedType, selectedSize,
    setSelectedColor, setSelectedType, setSelectedSize,
    designImageUrl, setDesignImageUrl,
    previewImageUrl, setPreviewImageUrl,
    currentJob, setCurrentJob,
  } = useStore();

  const [uploading, setUploading] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [uploadedFile, setUploadedFile] = useState<File | null>(null);
  const [previewLocal, setPreviewLocal] = useState('');

  // Load config on mount
  useEffect(() => {
    if (!config) {
      getTshirtConfig().then((res) => setConfig(res.data)).catch(console.error);
    }
  }, [config, setConfig]);

  // Poll for job completion
  useEffect(() => {
    if (!currentJob || currentJob.status === 'completed' || currentJob.status === 'failed') return;

    const interval = setInterval(async () => {
      try {
        const res = await getJob(currentJob.id);
        setCurrentJob(res.data);
        if (res.data.status === 'completed' && res.data.result_image_url) {
          setPreviewImageUrl(res.data.result_image_url);
          setGenerating(false);
          toast.success('Preview generated! 🎨');
        } else if (res.data.status === 'failed') {
          setGenerating(false);
          toast.error(res.data.error_message || 'Generation failed');
        }
      } catch (err) {
        console.error('Poll error:', err);
      }
    }, 2000);

    return () => clearInterval(interval);
  }, [currentJob, setCurrentJob, setPreviewImageUrl]);

  const handleFileSelect = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    // Validate
    if (file.size > 5 * 1024 * 1024) {
      toast.error('File too large. Max 5MB');
      return;
    }
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) {
      toast.error('Only JPG, PNG, WEBP allowed');
      return;
    }

    setUploadedFile(file);
    setPreviewLocal(URL.createObjectURL(file));

    // Upload
    setUploading(true);
    try {
      const res = await uploadDesign(file);
      setDesignImageUrl(res.data.image_url);
      toast.success('Design uploaded!');
    } catch (err: any) {
      toast.error(err.response?.data?.error || 'Upload failed');
      setUploadedFile(null);
      setPreviewLocal('');
    } finally {
      setUploading(false);
    }
  }, [setDesignImageUrl]);

  const handleGenerate = async () => {
    if (!designImageUrl) {
      toast.error('Please upload a design first');
      return;
    }
    if ((user?.credits ?? 0) <= 0) {
      toast.error('No credits left! Order to get more.');
      return;
    }

    setGenerating(true);
    setPreviewImageUrl('');
    try {
      const res = await generatePreview({
        tshirt_color: selectedColor,
        tshirt_type: selectedType,
        design_image_url: designImageUrl,
      });
      setCurrentJob({ id: res.data.job_id, status: 'pending' } as any);
      updateCredits(res.data.remaining_credits);
    } catch (err: any) {
      setGenerating(false);
      const msg = err.response?.data?.error || 'Generation failed';
      toast.error(msg);
    }
  };

  const handleOrder = () => {
    if (!previewImageUrl) {
      toast.error('Generate a preview first');
      return;
    }
    navigate('/checkout');
  };

  const colors = config?.colors.filter((c) => c.enabled) || [];
  const types = config?.types.filter((t) => t.enabled) || [];
  const sizes = config?.sizes || [];

  return (
    <div className="max-w-4xl mx-auto">
      <h1 className="text-2xl font-bold text-gray-900 mb-6">Design Your T-shirt</h1>

      <div className="grid md:grid-cols-2 gap-6">
        {/* Left: Controls */}
        <div className="space-y-6">
          {/* Step 1: Color */}
          <div className="card">
            <h3 className="font-semibold text-gray-900 mb-3 flex items-center gap-2">
              <span className="w-6 h-6 bg-primary-100 text-primary-700 rounded-full flex items-center justify-center text-xs font-bold">1</span>
              Choose Color
            </h3>
            <div className="flex gap-3">
              {colors.map((color) => (
                <button
                  key={color.name}
                  onClick={() => setSelectedColor(color.name)}
                  className={`relative w-12 h-12 rounded-xl border-2 transition-all ${
                    selectedColor === color.name
                      ? 'border-primary-500 scale-110 shadow-md'
                      : 'border-gray-200 hover:border-gray-300'
                  }`}
                  style={{ backgroundColor: color.hex }}
                  title={color.name}
                >
                  {selectedColor === color.name && (
                    <Check className={`w-4 h-4 absolute inset-0 m-auto ${
                      color.name === 'White' ? 'text-gray-800' : 'text-white'
                    }`} />
                  )}
                </button>
              ))}
            </div>
            <p className="text-sm text-gray-500 mt-2">{selectedColor}</p>
          </div>

          {/* Step 2: Type */}
          <div className="card">
            <h3 className="font-semibold text-gray-900 mb-3 flex items-center gap-2">
              <span className="w-6 h-6 bg-primary-100 text-primary-700 rounded-full flex items-center justify-center text-xs font-bold">2</span>
              Choose Style
            </h3>
            <div className="grid grid-cols-2 gap-3">
              {types.map((type) => (
                <button
                  key={type.slug}
                  onClick={() => setSelectedType(type.slug)}
                  className={`p-3 rounded-xl border-2 text-sm font-medium transition-all ${
                    selectedType === type.slug
                      ? 'border-primary-500 bg-primary-50 text-primary-700'
                      : 'border-gray-200 text-gray-600 hover:border-gray-300'
                  }`}
                >
                  {type.name}
                </button>
              ))}
            </div>
          </div>

          {/* Step 3: Size */}
          <div className="card">
            <h3 className="font-semibold text-gray-900 mb-3 flex items-center gap-2">
              <span className="w-6 h-6 bg-primary-100 text-primary-700 rounded-full flex items-center justify-center text-xs font-bold">3</span>
              Choose Size
            </h3>
            <div className="flex gap-2 flex-wrap">
              {sizes.map((size) => (
                <button
                  key={size}
                  onClick={() => setSelectedSize(size)}
                  className={`px-4 py-2 rounded-lg border-2 text-sm font-medium transition-all ${
                    selectedSize === size
                      ? 'border-primary-500 bg-primary-50 text-primary-700'
                      : 'border-gray-200 text-gray-600 hover:border-gray-300'
                  }`}
                >
                  {size}
                </button>
              ))}
            </div>
          </div>

          {/* Step 4: Upload */}
          <div className="card">
            <h3 className="font-semibold text-gray-900 mb-3 flex items-center gap-2">
              <span className="w-6 h-6 bg-primary-100 text-primary-700 rounded-full flex items-center justify-center text-xs font-bold">4</span>
              Upload Design
            </h3>
            <input
              ref={fileInputRef}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              onChange={handleFileSelect}
              className="hidden"
            />
            {!previewLocal ? (
              <button
                onClick={() => fileInputRef.current?.click()}
                disabled={uploading}
                className="w-full border-2 border-dashed border-gray-300 rounded-xl p-8 flex flex-col items-center gap-2 hover:border-primary-400 hover:bg-primary-50/30 transition-all"
              >
                <Upload className="w-8 h-8 text-gray-400" />
                <span className="text-sm text-gray-500">Tap to upload your design</span>
                <span className="text-xs text-gray-400">JPG, PNG, WEBP • Max 5MB</span>
              </button>
            ) : (
              <div className="relative">
                <img
                  src={previewLocal}
                  alt="Design"
                  className="w-full h-40 object-contain rounded-lg bg-gray-100"
                />
                {uploading && (
                  <div className="absolute inset-0 bg-white/80 flex items-center justify-center rounded-lg">
                    <Loader2 className="w-6 h-6 animate-spin text-primary-600" />
                  </div>
                )}
                <button
                  onClick={() => {
                    setUploadedFile(null);
                    setPreviewLocal('');
                    setDesignImageUrl('');
                  }}
                  className="absolute top-2 right-2 bg-white rounded-full p-1 shadow-sm text-gray-500 hover:text-red-500"
                >
                  ✕
                </button>
              </div>
            )}
          </div>
        </div>

        {/* Right: Preview */}
        <div className="space-y-4">
          <div className="card sticky top-20">
            <h3 className="font-semibold text-gray-900 mb-3">Preview</h3>
            
            <div className="aspect-[4/5] bg-gray-100 rounded-xl flex items-center justify-center overflow-hidden">
              {previewImageUrl ? (
                <img
                  src={previewImageUrl}
                  alt="T-shirt preview"
                  className="w-full h-full object-contain"
                />
              ) : generating ? (
                <div className="text-center">
                  <Loader2 className="w-10 h-10 animate-spin text-primary-600 mx-auto mb-3" />
                  <p className="text-sm text-gray-500">Generating preview...</p>
                  <p className="text-xs text-gray-400 mt-1">This takes 5-15 seconds</p>
                </div>
              ) : (
                <div className="text-center p-4">
                  <div
                    className="w-32 h-40 mx-auto mb-3 rounded-lg border-2 border-dashed border-gray-300"
                    style={{ backgroundColor: colors.find(c => c.name === selectedColor)?.hex || '#000' }}
                  />
                  <p className="text-sm text-gray-500">Upload & generate to see preview</p>
                </div>
              )}
            </div>

            {/* Credits Info */}
            <div className="mt-4 flex items-center gap-2 text-sm">
              <AlertCircle className="w-4 h-4 text-amber-500" />
              <span className="text-gray-600">
                Credits remaining: <strong>{user?.credits ?? 0}</strong>
              </span>
            </div>

            {/* Action Buttons */}
            <div className="mt-4 space-y-3">
              <button
                onClick={handleGenerate}
                disabled={!designImageUrl || generating || (user?.credits ?? 0) <= 0}
                className="btn-primary w-full flex items-center justify-center gap-2"
              >
                {generating ? (
                  <><Loader2 className="w-4 h-4 animate-spin" /> Generating...</>
                ) : (
                  <><Sparkles className="w-4 h-4" /> Generate Preview (1 credit)</>
                )}
              </button>

              {previewImageUrl && (
                <button
                  onClick={handleOrder}
                  className="btn-secondary w-full flex items-center justify-center gap-2 !border-primary-200 !text-primary-700 !bg-primary-50 hover:!bg-primary-100"
                >
                  <ShoppingCart className="w-4 h-4" />
                  Order T-shirt — ₹{((config?.price ?? 49900) / 100).toFixed(0)}
                </button>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
