scenes = [
 ("assets/landing.jpg", 8, "PaySplit - Salary automation for everyone"),
 ("assets/login.png", 8, "Sign in - Secure login with email and password"),
 ("assets/dashboard.png", 8, "Dashboard - Unallocated balance, savings vaults, cash flow"),
 ("assets/setup.png", 8, "Setup checklist - Get ready to receive salary"),
 ("assets/wallets.png", 8, "Wallets - Create wallets with targets and progress"),
 ("assets/createwallet.png", 8, "Create wallet - Name, target amount, color"),
 ("assets/dest1.png", 8, "Beneficiaries - Add people and accounts"),
 ("assets/splitrules.png", 8, "Split rules - Fixed or percentage, priority order"),
 ("assets/splitmodal.png", 8, "Add rule - Choose destination and amount"),
 ("assets/transactions.png", 8, "Activity - Every salary, split and payout tracked"),
 ("assets/txmodal.png", 8, "Transaction detail - Lines and status"),
 ("assets/receipt.png", 8, "Receipt - Download or share"),
 ("assets/kyc.png", 8, "KYC - BVN or NIN verification with Dojah"),
 ("assets/kyc1.png", 8, "KYC steps - Liveness and identity fields"),
 ("assets/kycmodal.png", 8, "KYC modal - Submit and track status"),
 ("assets/profile.png", 8, "Profile and settings - Account, security, notifications"),
 ("assets/adminlogin.png", 6, "Admin - Secure sign in"),
 ("assets/admin.png", 8, "Admin console - Overview and metrics"),
 ("assets/manageusers.png", 8, "Admin - Manage users and KYC status"),
 ("assets/adminsettings.png", 8, "Admin - Settings and operations"),
 ("assets/landing.jpg", 8, "Built with Go, React, Paystack, Monnify, Dojah, ZeptoMail"),
]
# concat
with open("concat.txt","w") as f:
    for img,dur,cap in scenes:
        f.write(f"file '{img}'\nduration {dur}\n")
# srt
def ts(sec):
    h=int(sec//3600); m=int((sec%3600)//60); s=int(sec%60); ms=int((sec-int(sec))*1000)
    return f"{h:02d}:{m:02d}:{s:02d},{ms:03d}"
t=0
entries=[]
for i,(img,dur,cap) in enumerate(scenes,1):
    start=t+0.2
    end=t+dur-0.2
    entries.append((i,start,end,cap))
    t+=dur
with open("captions.srt","w") as f:
    for i,start,end,cap in entries:
        f.write(f"{i}\n{ts(start)} --> {ts(end)}\n{cap}\n\n")
print("total seconds:", t)
