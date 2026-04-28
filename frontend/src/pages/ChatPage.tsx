import { useState, useEffect, useRef, useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import { Send, Paperclip, Loader2, RotateCcw, ShoppingCart, Sparkles, Image as ImageIcon } from 'lucide-react';
import toast from 'react-hot-toast';
import { sendChatMessage, getChatConversation, resetChatConversation, uploadDesign, getJob } from '../services/api';
import { useStore } from '../store/useStore';

interface Message {
  role: 'user' | 'assistant';
  content: string;
  imageUrl?: string;
  toolResult?: { tool: string; result: any } | null;
}

export default function ChatPage() {
  const navigate = useNavigate();
  const { user, updateCredits } = useStore();
  const [messages, setMessages] = useState<Message[]>([]);
  const [input, setInput] = useState('');
  const [loading, setSending] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [designUrl, setDesignUrl] = useState('');
  const [previewUrl, setPreviewUrl] = useState('');
  const [pendingJobId, setPendingJobId] = useState('');
  const [orderData, setOrderData] = useState<any>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  };

  useEffect(scrollToBottom, [messages]);

  // Load existing conversation
  useEffect(() => {
    getChatConversation()
      .then((res) => {
        const conv = res.data.conversation;
        if (conv?.messages?.length > 0) {
          setMessages(conv.messages.map((m: any) => ({
            role: m.role,
            content: m.content,
          })));
          if (conv.selections?.design_image_url) setDesignUrl(conv.selections.design_image_url);
          if (conv.selections?.preview_url) setPreviewUrl(conv.selections.preview_url);
          if (conv.selections?.job_id) setPendingJobId(conv.selections.job_id);
        } else {
          // Send initial "hi" to get welcome message
          handleSend('hi');
        }
      })
      .catch(() => {
        handleSend('hi');
      });
  }, []);

  // Poll for pending job
  useEffect(() => {
    if (!pendingJobId) return;
    const interval = setInterval(async () => {
      try {
        const res = await getJob(pendingJobId);
        if (res.data.status === 'completed' && res.data.result_image_url) {
          setPreviewUrl(res.data.result_image_url);
          setPendingJobId('');
          // Send a check message to advance conversation
          handleSend('check preview');
        } else if (res.data.status === 'failed') {
          setPendingJobId('');
          setMessages(prev => [...prev, {
            role: 'assistant',
            content: 'Preview generation failed. 😟 Would you like to try again?',
          }]);
        }
      } catch (e) { /* ignore */ }
    }, 3000);
    return () => clearInterval(interval);
  }, [pendingJobId]);

  const handleSend = useCallback(async (overrideMsg?: string) => {
    const msg = overrideMsg || input.trim();
    if (!msg || loading) return;

    if (!overrideMsg) {
      setMessages(prev => [...prev, { role: 'user', content: msg }]);
      setInput('');
    }

    setSending(true);
    try {
      const res = await sendChatMessage(msg, designUrl || undefined);
      const data = res.data;

      setMessages(prev => [...prev, {
        role: 'assistant',
        content: data.response,
        toolResult: data.tool_result,
      }]);

      // Handle tool results
      if (data.tool_result) {
        const { tool, result } = data.tool_result;

        if (tool === 'generate_preview' && result?.job_id) {
          setPendingJobId(result.job_id);
          if (result.remaining_credits !== undefined) {
            updateCredits(result.remaining_credits);
          }
        }

        if (tool === 'preview_ready' && result?.image_url) {
          setPreviewUrl(result.image_url);
        }

        if (tool === 'order_ready') {
          setOrderData(result);
        }
      }
    } catch (err: any) {
      const errorMsg = err.response?.data?.error || 'Something went wrong';
      setMessages(prev => [...prev, { role: 'assistant', content: `Error: ${errorMsg}` }]);
    } finally {
      setSending(false);
      inputRef.current?.focus();
    }
  }, [input, loading, designUrl, updateCredits]);

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    if (file.size > 5 * 1024 * 1024) {
      toast.error('File too large. Max 5MB');
      return;
    }

    setUploading(true);
    try {
      const res = await uploadDesign(file);
      setDesignUrl(res.data.image_url);
      toast.success('Design uploaded!');

      // Add visual upload message
      setMessages(prev => [...prev, {
        role: 'user',
        content: '📎 Uploaded design',
        imageUrl: URL.createObjectURL(file),
      }]);

      // Send to chat with design URL
      const chatRes = await sendChatMessage('I uploaded my design', res.data.image_url);
      setMessages(prev => [...prev, {
        role: 'assistant',
        content: chatRes.data.response,
        toolResult: chatRes.data.tool_result,
      }]);
    } catch (err: any) {
      toast.error(err.response?.data?.error || 'Upload failed');
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const handleReset = async () => {
    try {
      await resetChatConversation();
      setMessages([]);
      setDesignUrl('');
      setPreviewUrl('');
      setPendingJobId('');
      setOrderData(null);
      handleSend('hi');
      toast.success('Conversation reset!');
    } catch {
      toast.error('Failed to reset');
    }
  };

  const handlePlaceOrder = () => {
    if (orderData) {
      const store = useStore.getState();
      store.setSelectedColor(orderData.color || '');
      store.setSelectedType(orderData.type || '');
      store.setSelectedSize(orderData.size || '');
      store.setDesignImageUrl(designUrl);
      store.setPreviewImageUrl(orderData.preview_url || previewUrl);
      navigate('/checkout');
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  return (
    <div className="flex flex-col h-[calc(100vh-8rem)] max-w-3xl mx-auto">
      {/* Chat Header */}
      <div className="flex items-center justify-between px-4 py-3 bg-white rounded-t-2xl border border-gray-100">
        <div className="flex items-center gap-2">
          <div className="w-8 h-8 bg-primary-600 rounded-full flex items-center justify-center">
            <Sparkles className="w-4 h-4 text-white" />
          </div>
          <div>
            <h2 className="font-semibold text-gray-900 text-sm">PrintMyTee AI</h2>
            <p className="text-[10px] text-gray-500">{user?.credits ?? 0} credits remaining</p>
          </div>
        </div>
        <button onClick={handleReset} className="text-gray-400 hover:text-gray-600 p-1" title="Start over">
          <RotateCcw className="w-4 h-4" />
        </button>
      </div>

      {/* Messages */}
      <div className="flex-1 overflow-y-auto bg-gray-50 px-4 py-4 space-y-4 border-x border-gray-100">
        {messages.map((msg, i) => (
          <div key={i} className={`flex ${msg.role === 'user' ? 'justify-end' : 'justify-start'}`}>
            <div className={`max-w-[85%] ${
              msg.role === 'user'
                ? 'bg-primary-600 text-white rounded-2xl rounded-br-md'
                : 'bg-white text-gray-800 rounded-2xl rounded-bl-md border border-gray-100 shadow-sm'
            } px-4 py-3`}>
              {msg.imageUrl && (
                <img src={msg.imageUrl} alt="Upload" className="w-32 h-32 object-contain rounded-lg mb-2" />
              )}
              <p className="text-sm whitespace-pre-wrap leading-relaxed">{msg.content}</p>

              {/* Preview image inline */}
              {msg.toolResult?.tool === 'preview_ready' && msg.toolResult.result?.image_url && (
                <img
                  src={msg.toolResult.result.image_url}
                  alt="T-shirt preview"
                  className="w-full max-w-xs rounded-xl mt-3 border"
                />
              )}

              {/* Order ready button */}
              {msg.toolResult?.tool === 'order_ready' && (
                <button
                  onClick={handlePlaceOrder}
                  className="mt-3 bg-green-600 text-white px-4 py-2 rounded-xl text-sm font-medium flex items-center gap-2 hover:bg-green-700 transition-colors"
                >
                  <ShoppingCart className="w-4 h-4" />
                  Place Order — ₹499
                </button>
              )}

              {/* Generating indicator */}
              {msg.toolResult?.tool === 'generate_preview' && pendingJobId && (
                <div className="mt-3 flex items-center gap-2 text-xs text-primary-600">
                  <Loader2 className="w-3 h-3 animate-spin" />
                  Generating preview...
                </div>
              )}
            </div>
          </div>
        ))}

        {/* Preview image floating */}
        {previewUrl && !messages.some(m => m.toolResult?.tool === 'preview_ready') && (
          <div className="flex justify-start">
            <div className="bg-white rounded-2xl rounded-bl-md border border-gray-100 shadow-sm px-4 py-3">
              <p className="text-sm text-gray-600 mb-2">Here's your preview! 🎉</p>
              <img src={previewUrl} alt="Preview" className="w-full max-w-xs rounded-xl border" />
            </div>
          </div>
        )}

        {loading && (
          <div className="flex justify-start">
            <div className="bg-white rounded-2xl rounded-bl-md border border-gray-100 shadow-sm px-4 py-3">
              <div className="flex items-center gap-2">
                <div className="flex gap-1">
                  <span className="w-2 h-2 bg-gray-300 rounded-full animate-bounce" style={{ animationDelay: '0ms' }} />
                  <span className="w-2 h-2 bg-gray-300 rounded-full animate-bounce" style={{ animationDelay: '150ms' }} />
                  <span className="w-2 h-2 bg-gray-300 rounded-full animate-bounce" style={{ animationDelay: '300ms' }} />
                </div>
              </div>
            </div>
          </div>
        )}

        <div ref={messagesEndRef} />
      </div>

      {/* Input Area */}
      <div className="bg-white rounded-b-2xl border border-t-0 border-gray-100 p-3">
        <div className="flex items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            onChange={handleFileUpload}
            className="hidden"
          />
          <button
            onClick={() => fileInputRef.current?.click()}
            disabled={uploading}
            className="p-2.5 text-gray-400 hover:text-primary-600 hover:bg-primary-50 rounded-xl transition-colors"
            title="Upload design"
          >
            {uploading ? <Loader2 className="w-5 h-5 animate-spin" /> : <Paperclip className="w-5 h-5" />}
          </button>
          <input
            ref={inputRef}
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="Type a message..."
            className="flex-1 px-4 py-2.5 bg-gray-50 rounded-xl text-sm outline-none focus:bg-gray-100 transition-colors"
            disabled={loading}
          />
          <button
            onClick={() => handleSend()}
            disabled={!input.trim() || loading}
            className="p-2.5 bg-primary-600 text-white rounded-xl hover:bg-primary-700 transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
          >
            <Send className="w-5 h-5" />
          </button>
        </div>
        {designUrl && (
          <div className="flex items-center gap-1 mt-2 px-2">
            <ImageIcon className="w-3 h-3 text-green-600" />
            <span className="text-[10px] text-green-600 font-medium">Design uploaded ✓</span>
          </div>
        )}
      </div>
    </div>
  );
}
