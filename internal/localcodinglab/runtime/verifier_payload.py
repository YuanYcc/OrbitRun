# SPDX-License-Identifier: AGPL-3.0-only
# OrbitRun's narrow synthetic Case A verifier, NOT a general shell or provider adapter.
# Three unchanged frozen Go files, strict JSON guard, small trusted driver and original
# four-file Git seed are embedded so this module never fetches dependencies or model data.
import base64 as _va64
import hashlib as _vahash
import io as _vaio
import json as _vajson
import os as _vaos
from pathlib import Path as _VAPath
import re as _vare
import signal as _vasignal
import stat as _vastat
import subprocess as _vasp
import tempfile as _vatmp
import zipfile as _vazip

_VA_HEAD = "278c75700f61b73267670e1b17ac23376f596ddb"
_VA_BASE = "afd64a34ffbb904a20778dfeee4535f0da3d1ed6f147aba45b86ceea38494907"
_VA_EXPECT = {
    "elapsed.go": _VA_BASE,
    "elapsed_test.go": "ac61704f8a23ef1eeeb6bdacb031273d9c19700a800b421340ce7cef1cda503d",
    "go.mod": "1245c8b215e2ac0764b67d2e48aa8c5527b62f5e62f9146b5b307102178ede9c",
    "USER-ACCEPTANCE.md": "23c3b01ff87b517725b01b101fadaa421c70d43791f6a68e3b52bdbd98b24023",
}
_VA_PACK = (
    'P)h>@6aWAK2mk;8At-q=WHvAW001xm000I6003uiE^TjQ%gs+I%}G^A&n(F(P0~xw&(+V*%gM>rO-U^SvdR-nk~8$njJUYc^A!yB'
    'jEuMdP)h>@6aWAK2mk;8At*&mep(>{008O)001EX003!jbY*gGVQepCX>)L4bYo~?WMOc0WpXcPbzyR3E@y9@Q(bG@Fcf{Zf5lB6'
    'T8AZ0%Jxt)To_~>gRU)WI|d;X#kx*a+meywW+lykpFSKnS(6R+V$iud=iYO!H5|gt_2lQ^f~Ck64!%<4nq>^-7(RWuz8JiZM+3o&'
    '=ddDaP8JB1sfy_IflyLulp!lCAvHwZ`LjmV{n$mG3d;Cm_^1RoXC}-?X=xx^t~oPx9M(EJ?e@Z~<|*89QqI|;7PY#XKVqsQN;HA#'
    '%xd<bB)@=h-GjLh1+2n=Wl$h@mwJ#SFoKttE#%BG4Aikr;vb}7v?&>KAW_$nLq-aPVXzJZ*DL{NAikBXyfJ3cGs4aFZTS;8Is$u`'
    'j%K$1@#@$iOlihbea^6;s^PCg?{QDDG5G3>!Z-mNTYQPj3EG@w<i|3=cO>@gWX)VOzEgNvmve)e;}emvBt;IkThzuC1`bR-OtI1r'
    'yII;WJ$wcqP95?`LN=m6_W`A}^U?TL<R*-s=UTLr0B6NPF2$k`BDZ86N6y~_3syD?9aGw-YFTfXYRSy6X6EzaDN$&{9^2cQ3(|^~'
    'q?-C4Y-U}p)~+n18TFfx82PmaLB7|+UKekC_<77k8z*@j`JSyt>*Fxl?4fxHW`GN^G^<lB-y52$**{cX?<Je8e1E&?X2tK|r1y83'
    'b(`n3$@6Vs|0PN>BXyz22Y!Zozl7Z#H1}M=ZNa_Ew*Bb9!@b|P&|NJi;?Gy-<`w=1P)h>@6aWAK2mk;8At>aVk5(B6005#8001Na'
    '003!jbY*gGVQepKZ)0I>V_|b;VJ~oUZ)b90Z7*YJWn*hDXK$@nX>Z#`5dAFvim8CKWKGeOY*~qq0IAcoMX#Vqfue$HP~=Kpn_99<'
    '(owAHzxU1VQiqecEl|MLUUTgnZ<dFL^yc-;-+DjDRH#byzRQHF<xC2FN-w^7{X_34ihG61-+N_}-X?QFr7q?=S$LjYl!dOz_d4Aw'
    '2Yc1!8Mb(=<wA75!1L<&rJ$-z6jilu(t3q4(RD~dWyDm`Tl~=4^9~P5H;Tkkq)ja<Vy#qP3zDi9S|vFZWm;r7Nx(WS8kJS_uF$t2'
    '$V3TwFdZz#j20jRc~h57O_jVCkvD5pN`6USrp2O^xyS<6=1avS;|W_Bke@X=sb!(8WiQ<-BrR@4T8k{CX_L)G{qy%QpvVJSd7VOM'
    'LW_(}FUa~Ky37kDtmwe&RPSV+UQ-zvLgq-5N>JDMp?m6eI_$LQ4fDRKlW8t|Co&|q+Ls~SuoD8KlUA^%ZnPptHI|de$cnxavqEpU'
    '$2V?2pmoqHg_r&(m5}rih1j*~)?R19E?Fe$wNzr2B3|_=<wCXO0qYX^DGlSRIF7+krpyt09Y`fC&JB4Panu9){Bv4F%t6m7W;b^3'
    'ncN<a%XESrOVI1_4XxYnqoOp#=Kgt6lze><%4|tSS*IhBF_AHlE-swx4qI~p_M2u=nsr*BGE^gYv9>bOMuVokemrT_zze5NuoXbh'
    'w{nf@g99@+n%R=`jRltI1L1~jV$XIgqXX*O&0X`Xee2eosZLaS-CFe7A`*8=?%zjZS?VB~{>%FsQ3VQ8zmt_P(jKtva9D4P<Zg%1'
    'Mat4oKFL+x%JNYr>e)L#WJI~S*lIDaz=B}{5&QSusA*EvYGpX)MQw8RAz{a*{T>?lppF!0Z<1Fc+$5z<CL`Oz#p#ZOI3&Q|2h{A>'
    'GUa5zY)k4So55Q<5CtaIm&S4fq#U)fK#f*_ukm1lnb(=}Ic;&(>(ny6ZFkxmcouChfrLO>gR!`=0XUdmHF-_b_o!TbE7hDtE*3!6'
    'M8Bt0<arf-fVV7+g&5fVqQbc~k%2T%)Vx98U@nGQlg}YB{@6KwX)ct2X;A-7(L!~)xo`lIBn3tRpdaA!288btO_dOe#>f2$?^+PK'
    '3aRACq5#mk(#ScC6CRaNj{6f-UWv-JHLxEn7ax`*4bp(_4AXPNh}pq`Wn;x-c`%4M+qRr*YnCDt8fVUQYmTwknc|928C+QJro(>j'
    'p-Fv-dvH{@`C%NEUW@d$+V60`*kD3513;lGRz99=(qm<2zbd)(apyRQetmoCBeS;zYqxlb==g&;J`QPszi0SA3TcQDjL(jSj_j3O'
    'itKmpeqD}UH>9JJI1YkcDgDt9Jfo0~4fE#D+Vb`?;JdS-*7_Be=5D-Yn$vD(822gLXl{jX8+mB@MjP!QurA(29~iG>ZXFI@v)YX{'
    'a;E-7(tsYl4=k)^l}21|(TgnG&r83okt*9r;rfq}_IF9wEh=bn_mL+B-{oDRYAz>Wl{C+eG-?aPGgxNcD<KuPwm;f;4xj1hZBZw='
    'Niui@1Zb+DWtX(_u;aJ$zy2bIMx3%v(}JBnU;o(vDcMN2Byi;uy-uo1WHyNb8~`Jz(b20!=8YCCsM~dpH0o{V*&(3rOfHf4;%X|c'
    'lRH`HtA(r<30isAG$JeYBYfsTD6%X2euQhUa=DOow{2gxsDM<jq^@d8i#uSCd0s9Sjd=rcL1uKFXobEI@|k&!>J;sc63XOkhE}YM'
    'drOfR9wTwC;VY@qyvZ0a;g#OK&;?~kcL-96Dk_0)mD#6jC7>G5Sqq4z(5#;=t|FJ}ew*N{7TQ-Ulv=-!a$NOMIXt5NMm(N`^pwY^'
    'JYwQX9U16q>PIxmT9`NBr-Y-X`~Qs>HS;L>jFG^?%~lPYx#DVHn^_N6=pDH`_1)f6cb(qI-Lr?ofxF-{ON5;h$JUO9V!&%FX24o7'
    'i`~&^mwD*?*K3s?o4J*6>?Dq?atP?1?5hQ*v3kfv>$PpNyV%-Rx5d|=Ht`1^D&2W1)tlW>yZgp%4BCxvi$<@#EiP4CV6q-wIn+YE'
    'C)=|Y?oFLMh#Z7~mIDT($G$wc37#-snsqQ)n}^Rdv4Fb=Kj1WnZu1w;<4X8U8+=3&@BgDFTb4`K)gVWX27bIe$p+KWv)K^mN-XOQ'
    '@CS|r-y=)<;{reD=hQzsYgf;oQ-5@}b2dC{KU|jNyl8qwe1`FyMgxqliQC8bDdS-6vsP$(Lj3{T=-lo)j7?@hI&%cO4+QJ`vh5X#'
    '>-JlTPmcOQuRjbw+;WhZ;M=Bsj~n(2n!<&fPY#f%Cqw&{0x*_5Gj<#f9^ryTwrjaMWSX|mxbU!@Z8a+sB)1ACoA{~2<GuKKkEWK1'
    '?t@Hm3G@$K+qaL#<K}NrO9KQH000080000XD5ky`$Q%g(0NNY?03!eZ0BLS?WpZv|Y%gqYV_|G#VRL0+FK}{iXL4a}FJ*XeaxQ0Y'
    'l^NS^+sO4<{E87DEHV;l$!i3NA__>m!J=p$f@TX8b&Z0eMhY$7c1SsL9sPUHIWt2JDbn@^2u04h&biO{`kH<F`s=^EFLA`Pl6!yK'
    '@~nz?F&9hr>9?<6ykGpemuJb7RfN$Y+;dild@sV(vf{MJMa3LzWS5nQ^6b%u*D6lAZMl|JJr$hsQy~~Yk5R>*tx*;38Ggpuo?TzF'
    'JmW0ivFbZ#yEuz0&MGd_I17{Oyx=0Na>24N<t5wjB>(Y|W&Du~7K%+=iBLSTDBp4)*gh4E9pY?jjRXe?aaLKQj4^t9e`}4B858Us'
    'Dr23cVuFWT-cl_;Ai>?eRL>d}d8s&9qd5DL=LOs3c>)Zq-7$+;SVnP7=5ivod8)WeaP|zmtE0$R#MS|ugcEjk1@9|(|KEiD{HfMI'
    '8SDR6>jAv~cf!t6K*CQ>sjTHPM{71CF)r#H?*J)tN*5{T$U}Xu+2X?uVvLk7SqvuFg-OY+(HS;dvSq;1@W2hW^BG&bcdgM5tR5qL'
    '{t<pxiswgS7vXw&7vIBs`6I5P?{YaTxze8*d-+dgeq`o{m@I*A6i=u41Hn_p*^z5jrfpq9d_ci5o3aIdp^6W+YG_EuASv%2?p>6H'
    'FJ$aF8Jj-Q-XA7pK4dH9pYZ`k30PPZJli@|Im2x(ff1<*kcVcU4a-RJdy|gC>hx#>zJ2gw@Z>G-M7}Ph$Uw4?G(8S}`+l~37ao&}'
    'w6A{TsK0G1>G5>YXfI_U3b~&x0eo{`i&CM0aKa=z*;iNgjM+bb;&T<?b4|~Hp5wq?O0FF}feR@KT22FYgRiEZT3Do%B3Tn>GGh}L'
    'A5(mI_*mg%jgPT(P>)S0_94imL>-T9f&Dg?JI4q9SE*Q0^1Z*6y7keWDFGD(RcOfOmdgAh6ea%*)vC__88b={6a%VdGscC;1$hTK'
    'K?MT`QrU2+IE-PXTLeA}@l{oDQUpn4F?@y+xFnUNtfl$|tP_YLM1KR-Sv)xlC>K%&XX5}lW0VRXi{?0}_w<@@2?Fi_tv4@t#37F('
    'Zd5<0!pKayzQlJKV-Q`-M##cyLeE&f(aWnQ6zd?Y!*Xqs{Gv&w2=YwOt*LwMGpAthq#dCTNFzZfo3Sk~s_&?OpVz>C624|P^Vh7E'
    'C?^y?G{)2+!j2ER9Ave}N>q?*WIh)@cv?CKB8oV|!X2StPH*I5<A=O(Wrzc0#b8@9yf?7lgNlD5rsNT|n#v5DV!BXvm@X8fmd0I`'
    'iQyyixI%+H!_=^3c>$@iWZ21<Ob~{TeLp~J{|+tPAq-pt6#P-56dK@#+e>k#jY)0-93M>&C#~o--Q2k0ZT^J}k#1NAT|d0w_VUt0'
    'wXrYr!J$Zf?D}BX0Ru|Waw8M5ZP$K-{ft16Xpho<O24s@PCfCA&GXG60!Sq~7MNmV6xz|d1jbC0$_OJn%PUX;Fqed<!b$1aX6q4K'
    'r{=rmNfpXEr&hr2d=F!!xt72jE5gJb)`0J|2112vM+Ipr7)?1^i#mr{fDC4(v6XYn&{2NOs#mC#`fWlOqxp#l!4QS7`p&>+1~@gF'
    'D63GQ!ENZcf0ilGriIDU=*l>t%-BJ8uYFvC&1p!DF^=bhwijf3crKBgq#Rn#&s0#V6OI2BTk$_*oGM{F)+4fv&p^f}#7Ks7++u!n'
    'JM8phs-3O^1f(wI`NYXwQ-`MXbTdrVAmGJC961L%^QdEo`L8~L96CXIXoc~?2v>dR2+K0wXW=H{&WWjd){;~6KIwozAg@y={K+a>'
    'Pgip<;V}1i;N{SPOmfAiKFlBkVHU)M%%MR&yhW>i3XLuX&=dEPyZV6kpbgw~lzRN?Q8>!eG|wnl%x$@KS(XuA&ndHdECB@-abLB<'
    '1v7<O<8nhfzU*jSN@Ltvt2w8a2c9bGg;(`4CL-+^%2Y`NOL<|GPtk#Et`vplX-Bk6tm(iOA@S;r-rBu#7wyt3*Se`Cy=`4zvwuKk'
    'g6z;24keuBS;(R!FZq^X+NB}n0JIGRM0xRqmlt?tk>;T7q=ft`j+F`&Urh-rcU-p5f9I#larLc7GsHs1NJC4jVu3KKHGFQk_$H4h'
    'CqHvF9#${|4?cg(?@m7a-nVP6fn-NVA>d@}e<O&-(<Ql!^%>R&+lVbo7LE$J0K@UE>)MySqm3P(8XRhCCJHTR=tZ+rE47*Owl)s*'
    '{wdf}__d{{IH}b5ZFAX<=kyXF#aUexK}Mhaq=wI0*i>E+tm<78+FifaNw_qk(I)W;$@KriVKnEoBDC6yYCTN#X@||Ok7yNisKzhR'
    'nbKY)yin7i47!vC-RD1!VbZJU_(geLI)iZff?2lPURknINw0}Zuk|zgcHDHB$vQP8*z2k*i_K#wSoxH0pl|AH#s2J9jX~iCw9q-?'
    'HZWMQTEW$TRt+TRf&$xWJFS5Q4Q$+njT_jy3tJnoF37f8K5HP;8sc>zp52=9iZFwkZXYu^a7Ev7CV>&;2qk6<HCNu;#(8GDW?eTt'
    '!|+Wp*Pq&-XLUcF0^>O2#yv0;(o&64cOUK_!vt?7sS3_mygkYLV5pRO)+#|uIAR~U9>EYn-w``0d#6OWj03Z#F%V}InEFWUd2ehC'
    'ME4A%BQ%BcKvPJu9h9$i1<9#e0y^x+C-`}wH*|0TdLHZ$wT80x0|jEZ=fNg%K>&7k&qMt}VsDlV0q4QKA<@nQeWPYFPJQVYU%39}'
    'JkU034LuV*lS!V?UAkURbcaAE1~QXz4jL!^Mh(ge0BMW>T)&)2TRe@K^0IEsx|d+}-h{ECsh-z*Ti1n~0f*`u{x!${^$3#@WEz}='
    'GuPE)SJyO&pJ9R-QR%%b^VN#ni3`*T>oSl?Em|e{LUr#?>h3AsQT>!|z~+Y4<p#9fNm<++Vg@AguX$R8&?Qkjg@uE&o|3`IW4b@B'
    '_pbe}nb02%&WuAGx7NLdG3>Taz^L{L)mFFe4Zh-|aMoR%Mctv~ow2%{?vF9qV*oK=NWDV4w0cYf3L03@fdvL^+<}b^*t!E-o3IWD'
    'Ax-J8<32x}p#uLOP)h>@6aWAK2mk;8At)`*P!B2%005LB001Tc003!jbY*gGVQepKZ)0I>V_|b;VJ~oUZ)b90Z7*<gZ)b90Z7yeT'
    'ty*nw+sG0AEdGkMKE%?6q9xxUXyqtCTswh_Gzn}UdWCKHR^&=%Op!b;X~*^HzxSD$<%<>N<$wmonOx4!&OGzFqwejgvyVr=jo!tf'
    'Nv#>3L?$icMQn<xdj0m}yV1|Vc$B5dgSWS*KI-sRFOABJY+2})idT7JR@h*bR(7S6M3oP@iF`HBsx&f@N_4ucXv-oih$c>#iBV~m'
    'j#5+JXT`0Fh_Mbslb1RTK^T87tHK28wOVD7NtCY2o2;;^ylD<TP;seJb7u-=t2|F)W7XSC;Ry5DgjK2MIHWY6%fQQ@itKriIV(yv'
    '@OpidhFJuO_CDDx?bAY0;3RrlW_yr$rAvCTWf5lSoqNOvCMn~U>3c*Qmp9cs2(#55fJ#=Q$lT%SUYFs`-rfFQoR+3Yb+Q-5Hm5}$'
    '=^RUaZ|IToCn>mAVHszsRgtk_5zme2OSUMC1A_T1bO>xtN`6ae4^V$lkgwD+_NNBYn1Vq~TLWpLRM~>L7Uqx2*b?T^$ucXjVFi;E'
    '4&nGtmj>)3lbe*hL4`LaytRRcLu~m}+?o3Q-(X-i`2Hh<ZSZ$drA(+Qvb_56{@s5-8C&NpwI9`95~x!H<3rHYsDGY)c(1bgCli)F'
    '#4FWG7q?M%pOT&5W>fF6pA`{coc7^QrtkM*P1B!V1VM1M4m|#-a2AZFi?Xi<RvaTv!@_75=#0J$eFayDwh|nt5kBKUIRk>hi))O+'
    'EPo(OVbzr3i42{m)gsZQN@9RTUje=ZNuZ8(c+)NjaYs+qDThMvy=w#7{u-Wc3ebZRfbmI?kKqn)GHVD8=y{;R1aImd##D|8>9h{i'
    '`wULOR!Oofhn((nyZ~h8b4~yre)#b2`1N}nm%->H)x1D7-W=dve5_%bSkqsB{kWRDH6_?bw#4)4@!ONL^W)R@yyM?Ko*ti_oqV7p'
    'wYBjQhmz6Z{1hQ@r6u4qMZ>RP$7nem{d)TPT=vT+_*8`~VyzmC3D`TG#L@6THTwzR4mF~K!@W6S4x8T+0!6)tf+|icLsnq?vwNV3'
    'D2rie&2R?lO`OK|MvwqcIDD2yu>-Ae?p!E2Kk!bSVs@&^v0qO7a$jkLIAs$!#wv&W;8@1k{a;gL`~hl2V?Ubskq}2!p(Xwr+A(P6'
    'V}CyJ=Rz~jvc%{v$wI?+LnKy;JV-$Psly@zWa4DRk^Lp36w=thBJv*8+&Dv-h_uiVR|UjCC5{}Yc?G98>9V{DC`k}V<fa6ZuQ&z)'
    'P=uToiN@r@RZ&nNpcHfwATmlopNTQi5fY=hwtzp+ETbE!qm0u+1wW*?2soI1wKAv|k@cJ8gGUa{MWL4*haAu)@KGU*iikLYFTkzf'
    'Jd~?kj%UVqx`;U^q#Dxs3YpLBF_1oI;3aTM7`?=*aS%+#`@i@q*QC{rv9x8!hg0a{L5+O%+^7G(R4-?0Hd8w@^$P#<)w5@;@}GYO'
    '>byoljaoz`QPfuV`Gb1CH)@uIprQAfUF#*a{UVg)JzLGoLWf8Q0rK<;vc{H)D)_^VzC*d85Txu!#oRVYxhnwy-#HL+!($BF6{&BP'
    'fz{t%bW$G+w8*N$C86IvkC=nCt&&nnMNyAl?+i5P0^GlgtN8;GEs9whCx9`b_@=u5@T5Swo<Rx~(6^SHwD*x8e083cn#-rxd!yro'
    'DCM76n%IK_d@G9eGKK7M=)3kpDzCH>YtMr_sN<se=<3!?Qiu)SoBKgOPC4gXyWZ#8Rk!}I-gZjj78|=ZsILnqx?Vs~6Jf95l;x^|'
    '0)O*d5k~t$;fCdzilLs@BV4_nq;0Rq5quw8<MqJL>$%+M^&}5r;Wh?2GQ^$n>O<PX)Y=0lC`Fu+4U}L=p`w1G|9ZVo6?rFC*TMo#'
    'P)>q(IdB~osJ$LXBJA3nRqvc98Em(4uyThZ=;6~z>5lR!v>nSgu}PxA3Qn6}$jTM9bHS;;{}(hySK+H$M?0hvPY*t)$040lsOe0t'
    'E^e>99+}BDlEw?lW`kmgc-=>As^VgNMKQbE-=$YR<<}HliM`Rupg<VgA$=!T1>>Ge{{6l$sn_eRy?W8566nIJAPB7)6#CwIJOurz'
    'hSC>zVPPTD&PEpr5%g*vFRQGwAGnJkKE9f~c=>WN9(E;xV1CDaSsv2)Tj24To2nB3XRAh8fI&#f!v6P8WPd;kz9rzF*bse~baX?}'
    '6eM6h5C;Nl*MlKjwo9(Jd$LBI$afVF#qQEHI^!4Fy@ds~K|l(IL(1A?5-O~H;bNOFAbmU|UYiKXTFs+fc}2<cJM!iv@3Yz|9$DL|'
    'DDBM15k&IygJc9tyT;H!>M>rNE7E<8qiRlz$QrmKvHBziaa)j0>^D85#%12>G_P@a+=j~>xCq}Tf$~+gN$(z2-fiw8jL2tla+um<'
    'zR&PZIJx}uh{QHkqlvF5m(dd+YLLS~Ho>z+Z-<tY<Y4Y0`Vb`zuHr6Q)!pfo&Ze!;pVL!h!sMHhb1zG>KN0@x(zE!m4%XS0oHmZZ'
    'WFSY0m1~CP3C2&jnwD9>>3l~0GQDpq+tHS_>!{a5cmGZGsQYJOdNH!tEh;wqnrkZu`0Tzmu^vZAw(Lkd(ri-iHDHBl`_QTK4TMB1'
    'sKuobHPXFO`9i6TT9shAX?;9S2vCIxFx=gifAyHU>f)aZ!kN-JbteOP_a!(Vh0vGCgQpE!ak?(Vh-?CYMx@k#8G)wo%etJ^Tra22'
    'Ra|<Yq{K-BZRsyR=8SIVOv)J+n1MKm6G1wY??EHigf1{5D_=NkIXT<#HkWdKNX9ag<S9EZI!s2BE5{i$B<)UZOu~ZJsOfn1!zVe7'
    'JKYzb&Rk}s94+Jl)tn1j$I4Z}JrsXc&pF{Z#ZkrnFM5Af?ZzOEV)`YCQ;2)WE>1HstCQod*1_o{K3sc-t2nj8EVkj=!31BnVA5MF'
    '@`NwRw?o)*cDdIh9W~ea8r2;q;$JbXbj-4!lO&L6IX8Gn>~W9n_EW+AMCRz)a-=2)SS29vcQkVQ!P}YS)76(~w{W*aHRwIowoL;q'
    '3~m52?dVe91yHCK8rQJtcT1;p#cmC!Lg|{BTB}!TGX8-&EJkeefxP?bZpaN!qH)imA}6+{1LTo>GoX~R5g0qJ2O03rohJ8Db678l'
    '%HM4c-6td@e5DHqu87CT!WEhZnb*<mqZuWsdzyjroB-Wuyuj^R=|xH7$IdO)nw5s1gv~q^OmS^S4;L?EnijchEX@zf8=hLMu!Bme'
    '4rR_lw`eyNFAQJ8dF)~lQZj3)2dQ$c=!*RGb|Lrf?$sji_7p@cO}N=|qmj*z>n~v=2BO^{m;FT`w{QkOkefK&rQBna%pB`N5NBqA'
    '%mPR*@&e0mgC7)2?%G{r7L73(n?bIcE7nle%+)|3>LSy<7TVyjiWBB+1D<@J@%o?-W4<*h&uSyJD6*9seudDIO}6W1l1xzlKH_fu'
    '!DU+iP+=0C1Fy^UGOd5Az%&2aaM{01siA^scB7TQM%c8Cyo;<yiP$@rLd5qaFquVDwAYLi!Ai?Su%X<g`)Q<>K&Vj(Hm+t{w^}IC'
    '*|_n2NSg8l;4If^GXPL-ns*G3C*1=YjHxvd1L^wrg~AX*7Lg+F?SP8ru~|i<s3=}M(3D4}^p`1H-!T}-K>gy1&W7>%q@$Wi?E)hD'
    'hTME#Y{fkv`{xt?e7_a;Kpl<!qltgy)@rr~>Tv8IPW;1t9zv+~fx4a*ThCy4O*Eak3@LIB;KoB=)Cq#&!S&412@g)r<O}`2SGV)E'
    'rC=Y|&-1mJ626dwngQ>78{J3q8HVWBhL=S$`&N^a!Gp6T4za@htCP<s=m)X?iN-iXR{pUaku%9fd=>Oj!{vnMsvjI0_;<sCYTc9X'
    'L$w|@uJz4Ga8PhGG}kyJPp*1THNa)zZFa$zhATRR^v7ShD+SB!+<Y#PEAT~*7G6}Mw=kn_Tg9J!H|w6xL^7uk5V-cQXYKbcM`=a3'
    '@q`h+B2n$G!lCIzw=t<(s_q8ZeJg2~#?{qrboI<@yKFu@x64Q}(l_{w{m!WLvYxQYFQIt6><^#Fg??)rv${QdVl3+8wh?m!<tW$N'
    '5|)F)NhrS(yHe$f$G`@TcsLwV!Qu4A_utJS?p#Omp&sM%INj^<We*OG%P0+R_=g6xMDj~RGq9!dZaOp5vdunTFC~~>{DLz$&(z~<'
    '_H7);Ka)yPd+ehek9m#}oKM`}effLj){or!ky}4>>xXXraKB$y*5-n5+p#M|>0IGm<7VB!5dDC?m|WrNzdPP--d?HQ{oQVTrx^|K'
    'k|abS4yFSp9nr>NlkF@Gq3Tq(TkcL<9x?wCMF`8ssQd9}_-O1d+BLzvOYlMn#42rPQ48jVxoNeUo5Fd3v%;|ct)WSH?*CK}ykQ4A'
    'fhwq4G_YNJ{{v7<0|XQR000O8001E<qK-wPQvv`0h6Dfr2LJ#7ZDDC{E@y9zQc-K$Fc5zCuekW3Sj@4L6b4JHLSfzLC~a5@8<dhN'
    '_9f9OOGc8DhBW_ulI;YC?qM&I?$h0UpFUlh!gTWWcmIxOC=K>+bCi}ZIO;K6f1lj-&yzu4NwE#m6dqUH0KQ>XSvD64D`r3{$W&1<'
    'nVT3&W>;?G(xNUky46Jz?MCTW$OL!24JZwT%2D)9RhACRffuFH)+9m6vRAf5C>WPPgF+NQh%!?-m&^2zQ8IJ@SAJE-uS;%M)jV-3'
    'QYTat{T$csv|%<|rRz~ztC38kLS;;3%pglkt(KY<VL$@AEfLnJbDmi+R#$G@1u$X8cxlqYi)S5&WsQU{0X!<pMEA;iz~6jhTvQr;'
    'A1C*4y=YLMFjbY#5T2grTZ@N#Q-iT8xW%HhTbH;G7M09uBO>DU@C68zkuu4(UK&E_2+q!+4WEY3l!jb3^0|^GgdNP{8Bm`xwYjQn'
    '@=Lq^(^^^78j##}YRCn+KdZEa{Rh4t9lDM#x_RR^8WEqO*(L_m8pag3N`4~CuZ4)*@s7Kv_!xE6@N*eMH2i#dIUJBrLqci-SKFhK'
    '3wVF8$y`Hn)g*l+LsJQR<U8oUSu;^Fi$A6h_jUbg<6Rq3dMwa-(j2`*)PF#7kDD7mVMn#jEs``))Q-lk{o1j!*>UoGHdmF*F`pe~'
    'Y2Weh;;8<dv~EVt3zB+xdUQ1WLj1cAa5Hb0gMWZm-OA?vG=b97j2?xk_On5onIl&NLOQk{g?W4a--Z+7xXXJ8TBG6<c5hDSS58Fi'
    'gTGKq0|XQR000O8001E<c0n}(4iNwVx)lHb2mk;8b7f^@E_!KjomdA@Q){<PXws_)(nLWzBq0eQNEJZ{MruG%N*YaiM@0m#(u*J<'
    'ML+}<K@k*?jx_0^NSAWyO_U-cAiUf=zmH3P-^`nv%%03Xll85$_nB{<wLb$rYMSE!0DvA~f(W-Pw5{15B4=<Q0KiE8B|2f<Jc$H3'
    'J6EkZh)V;QS<7zY_^Ax1IyaA?OU{FGi>6)%GD;kd#=#fh;NVXx5o6hr>S1h|vCOvH3U+k*VxpxNTv%15_+B{1^n5T$MvZmAOD<H<'
    'G(&hbdLJHZVz~%6JXaOo#I>x}7ILn~C6wo&;lAvd>oM_JR-JE+cyC{QMtcKGaJQPgm=pg<>DnW!Tc#c374GgH_Y&eto<Z8bCXW_?'
    'RckZO%cgqoU60Y$yAq12ZHksc;BdoVPlQr$HQh|8uL*gVM{jm;YIN%7IqNiws_ajMsT8f@0ok!dpuv&)zb|{I-6hxllL`P}JFMT@'
    'i|FY^Zi2Vb`^)v}>?(bQys2?3@n{j0fvAe4n2>UwIKBh*jDWASOqO)K6X;votpi|7TUk!?cb)Tolo7Ciq&hJo3ywTvT+zlA_MGcx'
    '2UEIXhgm)C$#br+o;E7R8(NK?e9)|_<b2okD{FK79{?<^P~KLlMt=8w<*OUA?{Ki=6>3TejN1b8Uu53|bq-91N4vf_d!xfeDmFN)'
    'Htno`{Obs%6fu@T$*L*^tIz6qIPYsCrelupLghZr3i0LTt9Uipb9qa-&NVNc(YZd~ZHrqLE|7euJS3)j=1Eu88QO(_=bzA0RP7I1'
    'gUlD6f>#mws=QaZ>Tis}zWSb+el1ZxeeVp9yTlh+?o5VT4tiiYj6?+YTh;g{3~gg$UvynK#x~y!XyNm-1TFU^BZsb-aXo-L)XT8)'
    'eE?33=E`02NrzNc3x4)v-!A8CiB5-M7T@E7GdU4!yTMw1Ld0s}7I>lejW~zJh4~rY(|?2@>kl5%WT$1k9K7Vy7ijcZ7GJ_Ow6jlj'
    '^oi~2o2f~VGcj_|k;Bea&e@gF-l;Fysf%d=q1t35r8@i2x}BYa`klHm5|`0`PN7I<;Ez!GDJsCxwG3%RsusylUY-^J;3Qwg7;72H'
    'YG`U|8JK8X*3^=7CSZ&^WB3uwH6&y9h10S&`m0+GZx}r6;{dd&8N_gC!z*n*od?ycl3%(JD+!xV(!Ys`U*(I~+uvpikQDDxv&arT'
    'sQI}Yl>WUcPcI|yYf`?w+#uGkWBG)6iqJ+1)3H>K(-$E(dBUHJN`+Rpwav_xe_b*0$d-6E)#jZ;O5t2SoBT|Wc3hG6@;>UcwNZ!M'
    '$Fa$ciiiQhAL(K#SIfO8yFow9%SEGl(?z;?Rdr`j<qnB;IguvC`xd;sjD5|tEQt+@d*(lArxoW#B+Xt{FB~h4SJ>oR^qq@VwH0}%'
    'gwfs5v9^4mE<4Mq<R67N+3nHrU4ygxk!1m3BA$v_PXkFW5I%@5oH5D@d^Zy?16%G59sNO{cwk$&t)U6X8MNi;q1~hF1K<l}HC9_@'
    '(Ycc!qX{*g<y_fopA};Q46tlD)ft(Bsk=?N!<V3)&Df#724HBg*>zR{-Hx%u1U_2zb8Ayw@$DQRyelPhS#|=C=e}Uoc&!m2Cw#t~'
    '13e*lM=0-kl(;FB`xR4SlFz1k@)^gNvo-G5-nU1%Ois4p`jO{@QJ8@fYw)4;pgMfyl-6{jsaeK~kX9$?9O@*^6V0t1BDSuoXllNx'
    '#1YAtXO|UeICe5oc-_=8pm^M_NO4@^+xAI??hgKSZHsF!xOjFC+E~;lZ?_J#cN)0l_*%-0#+!W!I}e@FhE*i(;r@JY>n=Vx?cA#('
    '<dXfM^xNJYeyUqZ5lflyyQ#hj389axm3dN{PS6a>EVxg#MtLnVGP9SSzNZrFqJpjV$e##M#)f7}4Q!m(Sep9?5>cr@^Jh#vyIrP+'
    'l_uRX>xipW%VIQ;DF@}hRC^IZV6x82{IY*hH%eBqA(H{bzT(IneW6UQ1tu8u;|~nu_j!|*E1k|B=#AU6^51`)V*Q#JnLN_)jcN_F'
    '*_Aw!yCa&XA|ldD?J`isS($c_4=Nw1Hn-2N2+K+hIO%+|(WxYmKlFe?7WeLjNWUUydE`(ahn$^*7swUoNW^=2g5(h(MLYtI0E2B6'
    'AUFh6UIC$i023iN2m*_jhe8nwws52Zfq(<%0Zb44fF&d}V?CIi)@D$pY31kXm%RM!YjnXGHcI|DVP}+5#Q3;ym{lFt)D`lDUpL^?'
    '1HQ5h2fF8wYh{lr)uWsWCX|@mld7>yX8dob%HI!QZuMPn^Xjnd?sLup=e98F%LE(xvv;p@$<_V|WLy0ZhT&Zm2$?XpM75O;^n7}d'
    'H{)!yH-E!h+weAlX+7+*rrg$c4*0=(w(;KneaKTu`!>=N?M)@SH%B`V%I`OrL(VdP+W{~L3sJ-&ZHag=9<D$@AQgysqym-z#wrkz'
    '5HL{@Pr%9(5lCPrz=qrbX-O0s1BO8fU>Fz-g&5Ma_^|YPd-?dV(7SJX`t-M>u?rS?IG)*u-h*BfFVjc`wS0VXuyT6Lqtt{e2I;BU'
    '$r&U!<dwy$e3=c&fs=Cy)>m&u8C$b|rN&@x={mYI=qzqstnEZ<-hMfuRN0#s7C2BHl8lbZLiKHY^Vl%v%|<ki<5ivwD}Qf$lVZjz'
    'F7YX4zexZf_53{R(YjgifxE2K000B^Z|YXWg0M(=7?cRd!XV^w2~aqWNWc=1L<K0$77m3#Ay^0$Mt}ersJHg~fEZ)F7y$%xXT@cW'
    'Iwo;-Uu2MPU;f(A*LrO#8l7TO-4!W+6I@XIP6B2%j(<+n--IM??yaYF|H}u-)(dLYfd|vRt_wVma6e0k6$kT$wQBb_GRl^U?Tp5A'
    '8l`Rs-aBSq)|j}cak)TXK>`&M@0T2wFv=Jj5G|dMW;Z+BFOg!D{&CSeC-biS;G2c%7%JCvYP-N(;raB&yT$xf1=kCR7p>MIU1(Q9'
    '#ZA2$lYuBhjOb(fhFFOEX@`==I+NrpEjwmJ8-u6O+$_?e?%OZFLYv)_s4;RSo7o4iqy04t@7I7`H_f9ammH)0g%*92aal=Pn&Po*'
    'V$}Ao+p3MsUgF7&b!FFp_nu@6a0-MCzO-tcRSzs~Q+3byTSx(kwMBmkX_!u7XIGKjB;p|*FW#BKLwum@Zg9Sf=!SFB<*;VoX~iv#'
    'HX)sxD%JvIA)Wmtq(22&Eu>y@DjLFk&AQ@f^;5*GK1oIhxm`mfa5?jB9tcP$F0s?#3FlL34O}ktvH7aUnjCND%125i-+enPIM!z_'
    'vZO0Nq4;W&sD*HIBNjR8#$_3VU)S5_bLvuWOqSI;b-ki@X|re5@Z(<b6B*%$0>y)%MBqkq1Ss-)Q@o-PNuB4(J1!}W8B6cko*S8Q'
    '!c0|$OKZl<m={hh{21?Y0rSrX(g;A%ZUnE*67#I~PIptWtj6)oDiOxcIR2g)i>*i^Pg>KXYq4dz-)(wNYmJm<oO08=qhFM@bC7zz'
    'lPBR#=;JZF9>t4S+5JcyDq`AqqI<cSPdjNc-xL~C!dB;K)T~bbA$VKn3JH4mih|is`QDIG$A%3a@yr#{P#ag$qAo;pe~lGm&>6p5'
    'HDcQrsifmG1KkV>Fc53%7z*Yx@@-_IspQpU@-35VoL&QTaG6S~e;V~PI)~eUUb4q*NiTOO9P|m+zhA;H{+TTv7MN9*UNj5Xg3tMA'
    'Xye%4nQx$0QWyiiU{J$X$I&Lq>?U>e!KEs=(h;?&hT2NZwA|4hR_cgh{Y=gley1!1C<qRfm&e<};1B{BipPTCNJS_D2_@p7inb6q'
    'Q653Q1h!QKE&zDQ%Ayrl<k$dazgM}FG4&yVrJ2ENDK78x$k{Q}v0+v5>~-CiXLMZatC*D}xvB1ez3*e*UA}&w)KqBt0#mp`9x*`K'
    'F8DC2N=Zqf$acNFBXJ~L??t#5LlhnyY>r>zHWTQ-;QUpJdiBa~#;H$XKIfEoU1OAmi=RqBKjynj-`y|km+gj%gny$_!*vaNhD7$i'
    '(T`|l^SM@#ZgW=D+2K;}!K|rtR4l2|AlgyzAU?ZCV8Euo&^@<4#!ZIbYTB(%^`@)Q5Q2TV*lq2gNOrttEmx{ZdL1pGFVm)J-WPov'
    'Fd*irakPO?!yOXS$(}tK_?rge5FnzwEe?tRBjGSxEY=nWN8%7jm^?xrY>UJah<FGA3WY)CfyqGoeLvuT9R4>{EzTZSd^Sz{IESdp'
    'W3s~!Cp-M}|8)3o8GtHI#jbW+)hP%lsU7)=xsX&~aqIb6s=2mTU=}LNp<a%#EH0%Ek81`kX7$_-Zwd-4>cC;a1@cT1Z~aT#=+9zV'
    'M+|6$>gfcGW-mo6G^$PUJgKF%V?K8N+dZE9G^!u&`|}UKcL9O%e>#+Fhc3SLlAynVmR*wxMtAFSOTI%-e(RKW9SLqOp0JBPu{Aph'
    'uxw4EhCO&f4a2=<Qp)Yqb2eGcODwTBDl%i&o=;yTPAkR)cNL2=ETog1q_|bvPCo)(e4JMI&a7-F2dzav>ijckA|<Lbdpk&NCWSs='
    '=ZD35N?o!%&Gh-59D^HAEyQuxl|9Q&>fZ{r|Dq<HI9SX%(mR}yWd6s<P(;>q9ge4u=M~}GJq4Ioea5lopMU0j5NQAr)kd@uDvD;F'
    'L*C~%ip=~BPPC5Aw%{N{jP6v%?bi2_GKqd%F;!a|5B+>ATAO^@-@B~G=Fcx1DA3#-vn~?baz6UJTbc1c&i!Yz{MYk_<3KntoIoIg'
    ';dr7vd9NS|1Q<~Pi6p?l5F}V0Ou!=%wlF9Hr~qgsZy3F{R(&IIsZGoOb71g!$+~y+c1rLBGahorO%8@%x1*z_aX}h|eq$toLQ4;j'
    'bkLV12T16Sj%mt~!>eSDNs^rX6~}*}J&3lRAbTQ~;0bcZI=IljZ{+|8)6=}J?RR6Yw1~O0X&oHy&J%Km8eI{TrHr1H^%NIlt?&#u'
    'x^zu{q^CAHGbIPpuch&>F18MKk(awbsOZ@#8I)`bs7t05^x{%Gs0}S6sV6Jd)j=|TjR8+iU25+jH$h*QcD<L=Gs3uBF@ZBO&M!Ro'
    '?2lG0q=Op=MI{xhHM}RtTQKN9M+bk?Ik*srex7U09=0|%HdMGIr|{T|cg;l2>+Q21Dp5zqoTAp8=A@&W<6-Y`{8(btB-aL6ezjP0'
    '6_IHk2!~y>_qeYi0ULtr4E78U!-X4rNW&Nq;x3S}ZmvYJFr>$TTyrN8RxMEAHI7O8aeSG1qqR_0wK)$&zx}>0@qf)yEN=YcxDhW4'
    'oW#?w{IquT)K7(Z<{u@umse2F&g`3iXSE_b*U8XS9_x6EYgCZqPM5=5RsQ-rf4?$a$pTB!_bVg^1yc38(;Rm*1EcTLK!}}<9%-<>'
    '^Vlw2w56Y0M_2x#1h1Q<%u2?=J@J*Dw}`$0k6HB0a(S+qzx!poj2V{ut2uVH)a6mZRtR&gr_|)`0jZ8t|KCS1zdm<>fFlPnlsL*G'
    'i+|vN|8;;t38tK$55dJ$zh-Gl4CR!3h}oz5-ONmhryM2@@jP_@cC?`6ptS3U94C+cTk}rIL1~Q-IXLM5tx=}rpfm@E9G*=7)+$hP'
    'P`*D8Io>k=+qWqt2c>2oa^$f7TLq`&pcLXm4k+6{WSJ61slbOYcedZ_G35%BLVLJE2ip<Zr36w+<{|JL`#%NLK#%tC&B;psO49%U'
    '{v3a0{{v7<0Rj{Q6aWAK2mk;8At-q=WHvAW001xm000I60000000000004ji00000XKyZTZ)8wQ0Rj{Q6aWAK2mk;8At*&mep(>{'
    '008O)001EX0000000000004jiQ~&?~X>N37a&BR4FJx(RaA9;~XklbwaCBvIFK2aOa%3)NZ%|7C0u%!j000080000XDCC=uRv8BX'
    '0HP2803-ka00000000000Du9s0ssJMZggdGZeeUMY;R*>Y-3?_WnnLHa&KpHVQnvCXk}w-E@y90O928D0~7!N00;m803j%*z8J_H'
    '2><}v8~^|#00000000000001h0S^iQ0BLS?WpZv|Y%gqYV_|G#VRL0+FK}{iXL4a}FJ*XeaxQ0YP)h*<6ay3h000O8001E<EzVF6'
    'Dh&Vtlpz2BCIA2c0000000000fB|e1003!jbY*gGVQepKZ)0I>V_|b;VJ~oUZ)b90Z7*<gZ)b90Z7yeTP)h*<6ay3h000O8001E<'
    'qK-wPQvv`0h6Dfr2LJ#70000000000fC1Vd003=aX>KlOZ%|7C0u%!j000080000XD0V?L0S*xW0J;?b00;m800000000000Du8f'
    'BLDz%Wo2Y8dTDS_O9ci10000700#i&0RRAoGynhq00'
)
def _vasha(data):
    return _vahash.sha256(data).hexdigest()

def _vaerr(s):
    raise RuntimeError(s)

def _vaunzip(blob, maxfile, allowed=None):
    files = {}
    with _vazip.ZipFile(_vaio.BytesIO(blob)) as archive:
        entries = archive.infolist()
        if not 1 <= len(entries) <= 32:
            _vaerr("verifier_archive_scope")
        for entry in entries:
            name = entry.filename
            if (name in files or not _vare.fullmatch(r"[.A-Za-z0-9_/\-]+", name)
                    or any(x in ("", ".", "..") for x in name.split("/"))
                    or entry.file_size > maxfile or entry.is_dir()
                    or (allowed is not None and name not in allowed)):
                _vaerr("verifier_archive_scope")
            data = archive.read(entry)
            if len(data) != entry.file_size:
                _vaerr("verifier_archive_scope")
            files[name] = data
    return files

_vapacked = _va64.b85decode(_VA_PACK)
if _vasha(_vapacked) != "2c60f785451ab4d4caa871df6731f0051d2278bdf9ed61ba3e08842fefca7e8f":
    _vaerr("verifier_embedded_payload_hash")
_VA_BYTES = _vaunzip(_vapacked, 32768, ('go.mod', 'internal/dispatchadapter/guard.go', 'internal/localcasea/program/check.go', 'internal/localcasea/program/expr.go', 'internal/localcasea/program/program.go', 'main.go', 'seed.zip'))
if {k:_vasha(v) for k,v in _VA_BYTES.items()} != {'go.mod': 'ecae484e802b00c3f8863211b649df3e103f07be9c5e7a4ee5a4b8b58e6f1873', 'internal/dispatchadapter/guard.go': 'fc80c4a24d1fd8fd92234430df8c96cbaba24f0e7890164486605f72fd981256', 'internal/localcasea/program/check.go': 'e0dd677f58d70e2c76090a9633fd6c5ee364e75d04d02bf9cea051327ee24815', 'internal/localcasea/program/expr.go': 'abc5d28020c3d4331c59f677fbab66ec96154b298a83acf96155b2061b4642c4', 'internal/localcasea/program/program.go': '94c7c20778a9ba1cc4576adea9f1b77aec92441890f4aba7198afe611b231014', 'main.go': '9399356a5a0c31570517da1f6ce83a3ddd51bd72f1a0a0e290a83c7d952628bc', 'seed.zip': 'f233aa4923194cd102acd49f75ca7cb46a6004a6bd628a9866a32701197f6d04'}:
    _vaerr("verifier_embedded_sources_hash")
if _vasha(_VA_BYTES["seed.zip"]) != "f233aa4923194cd102acd49f75ca7cb46a6004a6bd628a9866a32701197f6d04":
    _vaerr("verifier_embedded_seed_hash")
_VA_SEED = _vaunzip(_VA_BYTES["seed.zip"], 16384)
if (not all(_vasha(_VA_SEED[n]) == h for n,h in _VA_EXPECT.items())
        or {n for n in _VA_SEED if not n.startswith(".git/")} != set(_VA_EXPECT)):
    _vaerr("verifier_embedded_seed_hash")
_vainstr = _vare.search(rb"(?m)^const Instructions = `([^`]+)`$", _VA_BYTES["internal/localcasea/program/program.go"])
if _vainstr is None:
    _vaerr("verifier_instructions_hash")
instructions = _vainstr.group(1).decode("utf-8")

# Deliberately use only preinstalled OS toolchains, never a path suggested by model,
# user environment, notebook contents or profile. No fallback installer.
_VA_GO_CANDIDATES = ("/usr/local/go/bin/go", "/usr/lib/go/bin/go", "/usr/bin/go")
_VA_GIT_CANDIDATES = ("/usr/bin/git", "/bin/git")
_VA_PREFIX = "orbitrun-a-"
def _vasystem_go():
    paths = list(_VA_GO_CANDIDATES)
    # Debian installs a versioned official tree, not necessarily an unversioned link.
    paths += [str(p) for p in sorted(_VAPath("/usr/lib").glob("go-1.*/bin/go"), reverse=True)
              if _vare.fullmatch(r"/usr/lib/go-1\.[0-9]+/bin/go", str(p))]
    for p in paths:
        f = _VAPath(p)
        if not f.is_file():
            continue
        f = f.resolve()
        if f.name != "go" or f.parent.name != "bin":
            continue
        gr = f.parent.parent
        marker = gr/"VERSION"
        if not marker.is_file() or not (gr/"src/runtime/runtime2.go").is_file() or not _vaos.access(f,_vaos.X_OK):
            continue
        ver = marker.read_bytes()[:180].splitlines()[0].decode("ascii", "ignore")
        m = _vare.fullmatch(r"go(\d+)\.(\d+)(\.\d+)?", ver)
        if m and (int(m[1]), int(m[2])) >= (1, 22):
            return str(f), str(gr)
    _vaerr("preinstalled_go_1_22_or_newer_required_no_download_attempted")

def _vasystem_git():
    for p in _VA_GIT_CANDIDATES:
        f = _VAPath(p)
        if f.is_file() and _vaos.access(f,_vaos.X_OK):
            return str(f.resolve())
    _vaerr("preinstalled_git_required_no_download_attempted")

def _vasafepath(p):
    return p.is_absolute() and ".." not in p.parts and p == p.resolve(strict=True)

def _vacall(argv, cwd, env, raw=b"", timeout=150, limit=196608):
    # Only internal, fixed Go/Git/verified helper invocations reach here. No shell,
    # transient auth env, stdin inherited from the notebook, or open file descriptors.
    p = _vasp.Popen(argv, cwd=str(cwd), env=env, stdin=_vasp.PIPE, stdout=_vasp.PIPE,
                    stderr=_vasp.STDOUT, close_fds=True, start_new_session=False)
    try:
        out, _ = p.communicate(input=raw, timeout=timeout)
    except _vasp.TimeoutExpired:
        # Inherit the Go supervisor's process group; never detach compiler/test
        # descendants. Do not signal the whole host group from this worker.
        try: p.kill()
        except ProcessLookupError: pass
        try: p.wait(timeout=5)
        finally:
            for pipe in (p.stdin,p.stdout):
                if pipe is not None: pipe.close()
        _vaerr("offline_verifier_process_time_limit")
    if len(out) > limit:
        _vaerr("offline_verifier_output_limit")
    return p.returncode, out

def _vafixed(case, argv, cwd=None, timeout=150):
    rc, out = _vacall(argv, cwd or case.repo, case._env, timeout=timeout)
    if rc:
        _vaerr("offline_verifier_fixed_tool_failed")
    return out

def _vagit(case, args):
    return _vafixed(case, [case._git, "--no-pager", "--no-optional-locks",
                           "-c","core.hooksPath=/dev/null","-c","core.fsmonitor=false",
                           "-c","core.attributesfile=/dev/null","-c","core.excludesfile=/dev/null",
                           "-c","core.untrackedcache=false","-c","maintenance.auto=false","-c","gc.auto=0"]+args)

def _vaenv(root):
    for name in ("home","cache","mods","gopath","tooltmp","xdg"):
        (root/name).mkdir(mode=0o700)
    d = str
    # Construct an allowlist from scratch: no inherited tokens, proxies, package mirrors,
    # provider credentials, preload flags, plugins, or arbitrary PATH entries.
    return {
        "PATH":"/usr/bin:/bin","HOME":d(root/"home"),"TMPDIR":d(root/"tooltmp"),
        "LC_ALL":"C","TZ":"UTC","XDG_CONFIG_HOME":d(root/"xdg"),
        "GIT_CONFIG_NOSYSTEM":"1","GIT_CONFIG_SYSTEM":"/dev/null","GIT_CONFIG_GLOBAL":"/dev/null",
        "GIT_ATTR_NOSYSTEM":"1","GIT_TERMINAL_PROMPT":"0","GIT_OPTIONAL_LOCKS":"0",
        "GIT_ALLOW_PROTOCOL":"","GIT_CEILING_DIRECTORIES":d(root),
        "GOTOOLCHAIN":"local","GOENV":"off","GOFLAGS":"-p=2 -buildvcs=false","GOWORK":"off",
        "GOPROXY":"off","GONOPROXY":"none","GOSUMDB":"off","GOVCS":"*:off","GOINSECURE":"",
        "GOTELEMETRY":"off","CGO_ENABLED":"0","GOMAXPROCS":"2","GOCACHE":d(root/"cache"),
        "GOMODCACHE":d(root/"mods"),"GOPATH":d(root/"gopath"),"GOTMPDIR":d(root/"tooltmp"),
    }

def _vawrite_fresh(p, b):
    p.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd = _vaos.open(p, _vaos.O_WRONLY|_vaos.O_CREAT|_vaos.O_EXCL|_vaos.O_NOFOLLOW, 0o600)
    with _vaos.fdopen(fd,"wb") as f:
        f.write(b)

def _vaid(p):
    s=p.lstat()
    if not _vastat.S_ISDIR(s.st_mode) or not _vasafepath(p):
        _vaerr("fixture_directory_identity_changed")
    return (s.st_dev,s.st_ino)

def _varegular(p, cap):
    # Only called with exact, prevalidated synthetic names and strictly scoped paths.
    fd=_vaos.open(p,_vaos.O_RDONLY|_vaos.O_NOFOLLOW|_vaos.O_NONBLOCK)
    with _vaos.fdopen(fd,"rb") as f:
        st=_vaos.fstat(fd)
        if not _vastat.S_ISREG(st.st_mode) or st.st_nlink!=1 or st.st_size>cap:
            _vaerr("fixture_file_not_regular_or_oversized")
        b=f.read(cap+1)
        if len(b)!=st.st_size:
            _vaerr("fixture_file_changed")
        return b

def _vascope(c, source_hash):
    if _vaid(c._root)!=c._root_id or _vaid(c.repo)!=c._repo_id:
        _vaerr("fixture_directory_identity_changed")
    dirs={""}
    for n in _VA_SEED:
        prefix = n.split("/")[:-1]
        dirs.update("/".join(prefix[:i]) for i in range(1, len(prefix)+1))
    tree=set(_VA_SEED)|dirs
    for rel in sorted(dirs):
        p=c.repo/rel; _vaid(p)
        expected={x.split("/")[-1] for x in tree if x and x.rpartition("/")[0]==rel}
        if set(_vaos.listdir(p))!=expected:
            _vaerr("fixture_scope_has_unexpected_entry")
    for n, wanted in _VA_SEED.items():
        actual=_varegular(c.repo/n, 131072 if n=="elapsed.go" else 16384)
        if n=="elapsed.go":
            if _vasha(actual)!=source_hash:
                _vaerr("fixture_target_changed")
        elif actual!=wanted:
            _vaerr("fixture_baseline_or_git_metadata_changed")
    if _vagit(c,["rev-parse","--verify","HEAD"]).strip()!=_VA_HEAD.encode():
        _vaerr("fixture_head_changed")

def _vatests(c):
    argv=[c._go,"test","-mod=readonly","-count=1","-timeout=12s","-json","./..."]
    rc, stream = _vacall(argv,c.repo,c._env,timeout=150)
    terminal={}; package=None; texts=[]
    for line in stream.splitlines():
        try: ev=_vajson.loads(line)
        except Exception: _vaerr("offline_fixture_did_not_produce_test_events")
        if not isinstance(ev,dict) or ev.get("Package")!="orbitrun-demo/elapsed":
            _vaerr("unexpected_go_fixture_event")
        action=ev.get("Action"); name=ev.get("Test")
        if action in ("pass","fail","skip"):
            if name:
                if name in terminal: _vaerr("duplicate_go_fixture_terminal_event")
                terminal[name]=action
            else:
                if package is not None: _vaerr("duplicate_go_fixture_terminal_event")
                package=action
        if action=="output" and isinstance(ev.get("Output"),str):
            texts.append(ev["Output"])
    return rc,terminal,package,"".join(texts)[:12000]

class _VACase:
    pass

def prepare_case(work):
    """Seed the PINNED isolated Git case and run real baseline tests. No model calls."""
    if _vaos.name!="posix" or not hasattr(_vaos,"O_NOFOLLOW"):
        _vaerr("linux_colab_only")
    work=_VAPath(work)
    if not _vasafepath(work) or not work.is_dir() or not any(
        work==base or base in work.parents for base in (_VAPath("/tmp"),_VAPath("/content"))):
        _vaerr("fresh_colab_tmp_or_content_directory_required")
    go,goroot=_vasystem_go(); git=_vasystem_git()
    c=_VACase()
    c._root=_VAPath(_vatmp.mkdtemp(prefix=_VA_PREFIX,dir=work))
    c._root_id=_vaid(c._root)
    c._env=_vaenv(c._root); c._env["GOROOT"]=goroot
    c._go,c._git=go,git; c._used=False
    c.repo=c._root/"case-a"; c.repo.mkdir(mode=0o700); c._repo_id=_vaid(c.repo)
    c._helper=c._root/"bounded-verifier"
    for n,b in _VA_SEED.items():
        _vawrite_fresh(c.repo/n,b)
    _vascope(c,_VA_BASE)
    if _vagit(c,["status","--porcelain=v1","-z","--untracked-files=all"])!=b"":
        _vaerr("fixture_not_clean_at_baseline")
    gov=_vafixed(c,[go,"version"]).decode("ascii","strict").strip()
    if not _vare.fullmatch(r"go version go\d+\.\d+(?:\.\d+)? linux/[a-z0-9_]+",gov):
        _vaerr("unexpected_go_toolchain_identity")
    c.go_version=gov
    # Verify the precise pre-existing failure, not just any nonzero build/test exit.
    rc, tests, pkg, txt=_vatests(c)
    if (rc!=1 or pkg!="fail" or tests!={"TestCoveredCore":"fail","TestCoveredInvalid":"pass","TestCoveredEmpty":"pass"}
            or "got 0s, not implemented; want 9m, nil" not in txt):
        _vaerr("pinned_fixture_did_not_show_expected_baseline_red")
    c.red_output=txt; c.red_exit=rc; c.base_commit=_VA_HEAD
    trusted=c._root/"verifier"
    trusted.mkdir(mode=0o700)
    for n,b in _VA_BYTES.items():
        if n!="seed.zip": _vawrite_fresh(trusted/n,b)
    _vafixed(c,[go,"build","-mod=readonly","-trimpath","-ldflags=-s -w","-o",str(c._helper),"."],cwd=trusted)
    c._helper_hash=_vasha(_varegular(c._helper,32<<20))
    if _vafixed(c,[str(c._helper),"instructions"],timeout=10)!=instructions.encode():
        _vaerr("trusted_compiled_verifier_instructions_mismatch")
    _vascope(c,_VA_BASE)
    c.instructions=instructions
    c.prompt="Implement only Covered as the structured program defined in the system message. Your output is the only proposed solution. The expected Go API and tests follow; no credentials, paths or external actions.\n"
    for n in ("USER-ACCEPTANCE.md","elapsed.go","elapsed_test.go"):
        c.prompt+="\n---"+n+"---\n"+_VA_SEED[n].decode("utf-8")
    return c

def evaluate_case(case,raw):
    """One model response -> bounded DSL -> 219 checks -> actual Git diff and go test.
    Rejections before write produce no diff and no green run; infrastructure errors
    cannot become success. Callers must not treat this scoped result as native Codex."""
    if type(case) is not _VACase: _vaerr("unknown_verifier_case")
    c=case
    _vascope(c,_VA_BASE)
    r={"status":"rejected","reason":"","passed":0,"total":0,"score":{"passed":0,"total":0},
       "red_output":c.red_output,"red_exit":c.red_exit,"green_output":"","green_ran":False,"green_exit":None,
       "base_commit":_VA_HEAD,"before_sha256":_VA_BASE,"after_sha256":None,"raw_sha256":None,
       "changed_files":[],"diff":"","report_kind":"synthetic_single_file_case_a_only","go_version":c.go_version}
    if c._used:
        r["reason"]="one_shot_already_used"; return r
    # Reservation is on disk using O_EXCL, also prevents duplicate calls in concurrent threads.
    try: _vawrite_fresh(c._root/"evaluation-reserved",b"one named model response only\n")
    except FileExistsError:
        r["reason"]="one_shot_already_used"; return r
    c._used=True
    _vascope(c,_VA_BASE)
    r["after_sha256"]=_VA_BASE
    if not isinstance(raw,bytes) or len(raw)==0 or len(raw)>16384:
        r["reason"]="invalid_or_oversized_model_program"; return r
    r["raw_sha256"]=_vasha(raw)
    if _vasha(_varegular(c._helper,32<<20))!=c._helper_hash:
        _vaerr("trusted_offline_verifier_binary_changed")
    rc,out=_vacall([str(c._helper)],c._root,c._env,raw,timeout=12)
    if rc: _vaerr("trusted_offline_verifier_failed")
    v=_vajson.loads(out)
    if (not isinstance(v,dict) or set(v)-{"passed","total","failure","source"} or
            type(v.get("passed")) is not int or type(v.get("total")) is not int or
            not 0<=v["passed"]<=v["total"] or v["total"] not in (0,219)):
        _vaerr("trusted_offline_verifier_bad_contract")
    r["passed"]=v["passed"]; r["total"]=v["total"]; r["score"]={"passed":v["passed"],"total":v["total"]}
    if v.get("failure"):
        if ("source" in v or v["passed"]==219 or v["failure"] not in
                ("invalid_bounded_program","fixture_behavior_mismatch","bounded_execution_limit")):
            _vaerr("trusted_offline_verifier_bad_contract")
        r["reason"]=v["failure"]; return r
    if (v["total"]!=219 or v["passed"]!=219 or not isinstance(v.get("source"),str)):
        _vaerr("trusted_offline_verifier_bad_contract")
    src=_va64.b64decode(v["source"],validate=True)
    if (not 32<len(src)<=131072 or not src.startswith(b"// Generated from the local model's validated bounded program.\npackage elapsed\n")
            or b"//go:" in src or b"/*" in src):
        _vaerr("unexpected_closed_language_emission")
    # No user/model text is executed as source; the only code written is the output
    # of the pinned, trusted AST renderer after all independent interpreter checks.
    digest=_vasha(src)
    if digest==_VA_BASE: _vaerr("no_actual_file_change")
    _vascope(c,_VA_BASE)
    stage=c._root/"validated-source"; _vawrite_fresh(stage,src)
    _vaos.replace(stage,c.repo/"elapsed.go")
    _vascope(c,digest)
    paths=_vagit(c,["diff","--name-only","-z","--no-ext-diff","--no-textconv","HEAD","--"])
    status=_vagit(c,["status","--porcelain=v1","-z","--untracked-files=all"])
    if paths!=b"elapsed.go\0" or status!=b" M elapsed.go\0":
        _vaerr("actual_git_diff_not_exactly_one_target")
    diff=_vagit(c,["diff","--no-color","--no-ext-diff","--no-textconv","--no-renames","HEAD","--","elapsed.go"]).decode("utf-8","strict")
    if not diff.startswith("diff --git a/elapsed.go b/elapsed.go\n"): _vaerr("missing_actual_git_diff")
    r["after_sha256"]=digest; r["changed_files"]=["elapsed.go"]; r["diff"]=diff
    rc,t,p,txt=_vatests(c)
    r["green_ran"]=True; r["green_exit"]=rc; r["green_output"]=txt
    _vascope(c,digest)
    if rc or p!="pass" or t!={"TestCoveredCore":"pass","TestCoveredInvalid":"pass","TestCoveredEmpty":"pass"}:
        r["reason"]="original_go_fixture_not_green"; return r
    r["status"]="passed"; r["reason"]=""; return r
