import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Shirt, Phone, Lock } from 'lucide-react';
import toast from 'react-hot-toast';
import { sendOTP, verifyOTP } from '../services/api';
import { useStore } from '../store/useStore';

export default function LoginPage() {
  const [phone, setPhone] = useState('');
  const [otp, setOtp] = useState('');
  const [step, setStep] = useState<'phone' | 'otp'>('phone');
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();
  const { setAuth } = useStore();

  const handleSendOTP = async (e: React.FormEvent) => {
    e.preventDefault();
    if (phone.length < 10) {
      toast.error('Enter a valid phone number');
      return;
    }
    setLoading(true);
    try {
      const res = await sendOTP(phone);
      toast.success('OTP sent!');
      // In dev mode, auto-fill OTP
      if (res.data.otp) {
        setOtp(res.data.otp);
      }
      setStep('otp');
    } catch (err: any) {
      toast.error(err.response?.data?.error || 'Failed to send OTP');
    } finally {
      setLoading(false);
    }
  };

  const handleVerifyOTP = async (e: React.FormEvent) => {
    e.preventDefault();
    if (otp.length !== 6) {
      toast.error('Enter 6-digit OTP');
      return;
    }
    setLoading(true);
    try {
      const res = await verifyOTP(phone, otp);
      setAuth(res.data.user, res.data.token);
      toast.success('Welcome! 🎉');
      navigate('/');
    } catch (err: any) {
      toast.error(err.response?.data?.error || 'Invalid OTP');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen bg-gradient-to-br from-primary-50 to-blue-50 flex items-center justify-center p-4">
      <div className="w-full max-w-sm">
        {/* Logo */}
        <div className="text-center mb-8">
          <div className="inline-flex items-center justify-center w-16 h-16 bg-primary-600 rounded-2xl mb-4">
            <Shirt className="w-8 h-8 text-white" />
          </div>
          <h1 className="text-2xl font-bold text-gray-900">PrintMyTee</h1>
          <p className="text-gray-500 mt-1">Design your custom T-shirt with AI</p>
        </div>

        {/* Form */}
        <div className="card">
          {step === 'phone' ? (
            <form onSubmit={handleSendOTP}>
              <h2 className="text-lg font-semibold text-gray-900 mb-4">Login with Phone</h2>
              <div className="relative mb-4">
                <Phone className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
                <input
                  type="tel"
                  placeholder="Enter phone number"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value.replace(/\D/g, '').slice(0, 10))}
                  className="input-field pl-11"
                  autoFocus
                  inputMode="numeric"
                />
              </div>
              <button
                type="submit"
                disabled={loading || phone.length < 10}
                className="btn-primary w-full flex items-center justify-center gap-2"
              >
                {loading ? <div className="spinner" /> : 'Send OTP'}
              </button>
            </form>
          ) : (
            <form onSubmit={handleVerifyOTP}>
              <h2 className="text-lg font-semibold text-gray-900 mb-1">Enter OTP</h2>
              <p className="text-sm text-gray-500 mb-4">Sent to +91 {phone}</p>
              <div className="relative mb-4">
                <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
                <input
                  type="text"
                  placeholder="6-digit OTP"
                  value={otp}
                  onChange={(e) => setOtp(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  className="input-field pl-11 text-center text-xl tracking-[0.5em]"
                  autoFocus
                  inputMode="numeric"
                />
              </div>
              <button
                type="submit"
                disabled={loading || otp.length !== 6}
                className="btn-primary w-full flex items-center justify-center gap-2"
              >
                {loading ? <div className="spinner" /> : 'Verify & Login'}
              </button>
              <button
                type="button"
                onClick={() => { setStep('phone'); setOtp(''); }}
                className="w-full text-center text-sm text-gray-500 mt-3 hover:text-gray-700"
              >
                Change phone number
              </button>
            </form>
          )}
        </div>

        <p className="text-center text-xs text-gray-400 mt-6">
          You get 2 free AI preview credits on signup!
        </p>
      </div>
    </div>
  );
}
