import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeft, CreditCard, Loader2 } from 'lucide-react';
import toast from 'react-hot-toast';
import { createOrder, createPayment } from '../services/api';
import { useStore } from '../store/useStore';
import type { Address } from '../types';

export default function CheckoutPage() {
  const navigate = useNavigate();
  const { selectedColor, selectedType, selectedSize, designImageUrl, previewImageUrl, config } = useStore();
  const [loading, setLoading] = useState(false);
  const [address, setAddress] = useState<Address>({
    name: '', line1: '', line2: '', city: '', state: '', pincode: '', phone: '',
  });

  if (!previewImageUrl) {
    return (
      <div className="text-center py-20">
        <p className="text-gray-500 mb-4">No preview generated yet</p>
        <button onClick={() => navigate('/')} className="btn-primary">Go to Designer</button>
      </div>
    );
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!address.name || !address.line1 || !address.city || !address.state || !address.pincode || !address.phone) {
      toast.error('Please fill all required fields');
      return;
    }

    setLoading(true);
    try {
      const orderRes = await createOrder({
        tshirt_color: selectedColor,
        tshirt_type: selectedType,
        size: selectedSize,
        design_image_url: designImageUrl,
        preview_image_url: previewImageUrl,
        shipping_address: address,
      });

      // Create payment
      const paymentRes = await createPayment(orderRes.data.id);

      // In production, integrate Razorpay checkout here
      // For MVP, simulate payment success
      toast.success('Order placed successfully! 🎉');
      navigate(`/order/${orderRes.data.id}`);
    } catch (err: any) {
      toast.error(err.response?.data?.error || 'Failed to place order');
    } finally {
      setLoading(false);
    }
  };

  const price = ((config?.price ?? 49900) / 100).toFixed(0);

  return (
    <div className="max-w-2xl mx-auto">
      <button onClick={() => navigate(-1)} className="flex items-center gap-1 text-gray-500 mb-4 hover:text-gray-700">
        <ArrowLeft className="w-4 h-4" /> Back
      </button>

      <h1 className="text-2xl font-bold text-gray-900 mb-6">Checkout</h1>

      <div className="grid md:grid-cols-3 gap-6">
        {/* Order Summary */}
        <div className="md:col-span-1">
          <div className="card">
            <img src={previewImageUrl} alt="Preview" className="w-full aspect-[4/5] object-contain rounded-lg bg-gray-100 mb-3" />
            <div className="text-sm space-y-1 text-gray-600">
              <p><strong>Color:</strong> {selectedColor}</p>
              <p><strong>Type:</strong> {selectedType}</p>
              <p><strong>Size:</strong> {selectedSize}</p>
            </div>
            <div className="mt-3 pt-3 border-t">
              <p className="text-xl font-bold text-gray-900">₹{price}</p>
              <p className="text-xs text-gray-400">Inclusive of all taxes</p>
            </div>
          </div>
        </div>

        {/* Shipping Form */}
        <div className="md:col-span-2">
          <form onSubmit={handleSubmit} className="card space-y-4">
            <h2 className="font-semibold text-gray-900">Shipping Address</h2>
            
            <input
              className="input-field" placeholder="Full Name *" value={address.name}
              onChange={(e) => setAddress({ ...address, name: e.target.value })}
            />
            <input
              className="input-field" placeholder="Address Line 1 *" value={address.line1}
              onChange={(e) => setAddress({ ...address, line1: e.target.value })}
            />
            <input
              className="input-field" placeholder="Address Line 2 (Optional)" value={address.line2}
              onChange={(e) => setAddress({ ...address, line2: e.target.value })}
            />
            <div className="grid grid-cols-2 gap-3">
              <input
                className="input-field" placeholder="City *" value={address.city}
                onChange={(e) => setAddress({ ...address, city: e.target.value })}
              />
              <input
                className="input-field" placeholder="State *" value={address.state}
                onChange={(e) => setAddress({ ...address, state: e.target.value })}
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <input
                className="input-field" placeholder="Pincode *" value={address.pincode}
                onChange={(e) => setAddress({ ...address, pincode: e.target.value.replace(/\D/g, '').slice(0, 6) })}
                inputMode="numeric"
              />
              <input
                className="input-field" placeholder="Phone *" value={address.phone}
                onChange={(e) => setAddress({ ...address, phone: e.target.value.replace(/\D/g, '').slice(0, 10) })}
                inputMode="numeric"
              />
            </div>

            <button
              type="submit" disabled={loading}
              className="btn-primary w-full flex items-center justify-center gap-2 mt-4"
            >
              {loading ? <Loader2 className="w-4 h-4 animate-spin" /> : <CreditCard className="w-4 h-4" />}
              {loading ? 'Processing...' : `Pay ₹${price}`}
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}
