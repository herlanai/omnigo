"""Build Sky Pass assets from an empty Blender scene. Run with blender -b -t 4 -P build.py."""
from pathlib import Path
import gzip
import random
import struct
from math import cos, sin, pi, exp, sqrt, copysign

import bpy
from mathutils import Vector, noise

root = Path(__file__).resolve().parents[1]
out = root / 'flight' / 'models'
out.mkdir(exist_ok=True)
bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
bpy.context.preferences.filepaths.save_version = 0
rng = random.Random(417)
noise.seed_set(127)
models = {}
materials = {}

# Local axes in game metres. In Blender +Y points towards the helmet.
def xyz(p):
    x,y,z = p
    return (x,-z,y)

def material(name, rgb, tag=1, rough=.84):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    color = tuple(((v/255.)**2.2) for v in bytes.fromhex(rgb))+(1.,)
    mat.diffuse_color = color
    node = mat.node_tree.nodes.get('Principled BSDF')
    node.inputs['Base Color'].default_value = color
    node.inputs['Roughness'].default_value = rough
    materials[mat.name] = bytes.fromhex(rgb)+bytes([tag])
    return mat

ember = material('Rescue orange ripstop','ef4c19')
deep = material('Reinforced sleeve','a02e10')
slate = material('Graphite double weave','202f3a')
web = material('Charcoal webbing','101b25')
silver = material('Retroreflective piping','f3e5bc')
shell = material('Ceramic helmet','eceae3',2,.42)
visor = material('Smoked lens','162734',3,.2)
rock = material('Striated limestone','887964',4)
wood = material('Bark','473728',5)
foliage = [material('Spruce '+str(i),c,5) for i,c in enumerate(['103026','18402c','235032','31643a','4e783f'])]

def group(name):
    coll = bpy.data.collections.new(name)
    scene.collection.children.link(coll)
    models[name] = coll
    return coll

def mesh(name, verts, faces, mats, indices=None):
    me = bpy.data.meshes.new(name)
    me.from_pydata([xyz(p) for p in verts], [], faces)
    me.update()
    for mat in mats:
        me.materials.append(mat)
    for f in me.polygons:
        f.use_smooth = True
        if indices:
            f.material_index = indices[f.index]
    obj = bpy.data.objects.new(name,me)
    collection.objects.link(obj)
    return obj

def grid(name,rows,mat,loop=True,paint=None):
    w = len(rows[0])
    faces, colors, mats = [],[],[]
    for j in range(len(rows)-1):
        for i in range(w if loop else w-1):
            a,b = j*w+i,j*w+(i+1)%w
            faces.append((a,b,b+w,a+w))
            col = paint(i,j) if paint else mat
            if col not in mats:
                mats.append(col)
            colors.append(mats.index(col))
    return mesh(name,[v for row in rows for v in row],faces,mats,colors)

def loft(name,stations,mat,n=18,paint=None):
    rows = []
    for x,y,z,rx,ry in stations:
        rows.append([(x+rx*cos(2*pi*i/n), y+ry*sin(2*pi*i/n), z) for i in range(n)])
    return grid(name,rows,mat,paint=paint)

def oval(name,x,y,z,rx,ry,rz,mat,n=16):
    rows=[]
    for i in range(n//2+1):
        a=pi*(i/n*2-.5)*.999
        rows.append((x,y,z+rz*sin(a),rx*cos(a),ry*cos(a)))
    return loft(name,rows,mat,n)

def tube(name,points,radius,mat,sides=7):
    rows=[]
    for i,p in enumerate(points):
        tangent=(Vector(points[min(i+1,len(points)-1)])-Vector(points[max(0,i-1)])).normalized()
        a=tangent.cross(Vector((0,1,0))).normalized()
        b=tangent.cross(a)
        rows.append([Vector(p)+radius*(cos(j*2*pi/sides)*a+sin(j*2*pi/sides)*b) for j in range(sides)])
    return grid(name,rows,mat)

collection=group('Flight suit')
loft('Thorax and hips',[(0,y,z,w,h) for z,y,w,h in [
    (-.61,.035,.10,.074),(-.51,.045,.21,.118),(-.425,.047,.256,.142),
    (-.29,.035,.225,.148),(-.105,.02,.177,.12),(.019,.015,.176,.115),
    (.125,.005,.198,.115),(.235,.003,.141,.081),(.258,0,.05,.041)]],slate,32)
oval('Neck gaiter',0,.08,-.60,.105,.10,.123,web)
oval('Helmet shell',0,.126,-.698,.144,.145,.175,shell,32)
oval('Visor',0,.105,-.762,.147,.099,.138,visor,28)
oval('Collar seal',0,.105,-.58,.12,.106,.045,web)
for side in (-1,1):
    oval('Visor pivot',.142*side,.11,-.727,.012,.029,.031,web)
    oval('Retainer',.151*side,.11,-.727,.006,.011,.013,silver)
    tube('Helmet vent',[(.048*side,.126+.142*cos(t),-.698+.168*sin(t)) for t in [-.53,-.35,-.15,.05,.25,.45,.62]],.005,web)
    # Elliptical arm sections run from shoulder to wrist. The inflated cells
    # extend to a concave trailing edge, with no flat triangular wing plates.
    def arm(t):
        return (side*(.17+.829*t), .048-.083*t+.024*sin(4*t), -.435+.29*t+.092*t*t)
    rows=[]
    for j in range(19):
        t=j/18
        x,y,z=arm(t)
        r=.111-.061*t+.009*cos(t*3*pi)
        rows.append([(x,y+r*cos(a),z+r*1.18*sin(a)) for a in (i*pi/9 for i in range(18))])
    grid('Tapered sleeve',rows,ember,paint=lambda i,j: web if j>=16 else silver if j==14 else deep if j in (6,7) else ember)
    x,y,z=arm(1)
    oval('Leather palm',x+side*.041,y,z+.014,.097,.044,.063,slate)
    for i in range(4):
        oval('Glove finger',x+side*(.107-.006*abs(i-1)),y-.01,z-.02+.023*i,.057,.022,.014,web,10)
    oval('Thumb',x+.04*side,y-.009,z+.077,.052,.024,.021,web,10)
    rows=[]
    for j in range(15):
        f=j/14
        row=[]
        for i in range(45):
            t=i/44
            x,y,z=arm(t)
            width=.932*(1-t)**1.27+.046
            y+=.056*(1-f)+sin(f*pi)*(.056+.009*cos(2*pi*t*11))-.031*f
            row.append((x+side*f*.142*(1-t),y,z+width*f))
        rows.append(row)
    def panels(i,j):
        if j==13 or i>=41: return web
        if i in (7,8,31) or j==12: return silver
        if i<7 or i>31: return slate
        return deep if i in (10,28) else ember
    grid('Ram air upper skin',rows,ember,False,panels)
    grid('Lower skin',[[(x,y-.074*sin(j*pi/14)-.008,z) for x,y,z in row] for j,row in enumerate(rows)],deep,False)
    for i in [9,13,17,21,25,29]:
        tube('Stitched rib',[row[i] for row in rows[1:]],.0026,deep,5)
    # Shaped thighs, bent knees and enclosed soles.
    stations=[(.085,0,.119,.102),(.16,0,.123,.119),(.315,.013,.114,.106),(.45,.024,.097,.087),(.505,.02,.093,.078),(.56,.009,.088,.08),(.68,-.012,.092,.081),(.795,-.023,.078,.073),(.887,-.04,.063,.063),(.951,-.047,.056,.058)]
    def leg(z): return side*(.06+.315*z)
    loft('Articulated leg',[(leg(z),y,z,w,h) for z,y,w,h in stations],slate,22,
         lambda i,j: silver if j==5 else (ember if (i<4 if side==1 else 7<i<12) and j<7 else slate))
    x=leg(.95)
    oval('Boot upper',x,-.103,.983,.077,.132,.106,slate)
    oval('Moulded outsole',x,-.111,1.044,.079,.144,.058,web)
    for j in range(5):
        y=-.18+j*.038
        tube('Tread',[(x-.05,y,1.076),(x,y+.01,1.104),(x+.05,y,1.076)],.006,slate,5)
    tube('Harness',[(side*x,y,z) for x,y,z in [(.117,.141,-.531),(.185,.161,-.419),(.175,.15,-.29),(.143,.106,-.05),(.18,.076,.11),(.17,.077,.21)]],.022,web)
    tube('Harness binding',[(side*x,y,z) for x,y,z in [(.117,.166,-.531),(.185,.186,-.419),(.175,.174,-.29),(.143,.131,-.05)]],.004,silver)
grid('Tail cells',[[(leg(z)*t,.043+.036*(1-t*t)+.007*cos(7*pi*t)-z*.073,z)
                     for t in [i/14 for i in range(-14,15)]] for z in [.19+i*.043 for i in range(17)]],
     ember,False,lambda i,j: web if j==15 else silver if j==14 else deep if i in (5,22) else ember)
loft('Parachute container',[(0,y,z,w,h) for z,y,w,h in [
     (-.48,.15,.105,.04),(-.417,.171,.157,.076),(-.29,.176,.159,.091),
     (-.18,.169,.153,.092),(.027,.135,.135,.066),(.116,.111,.123,.05),(.147,.113,.089,.026)]],web,28)
for side in [-1,1]:
    tube('Container piping',[(side*x,y,z) for x,y,z in [(.08,.197,-.466),(.124,.229,-.39),(.131,.229,-.26),(.104,.205,-.11),(.091,.174,.037),(.057,.153,.111)]],.0065,ember)
    tube('Compression straps',[(side*.123,.231,-.313),(side*.071,.262,-.239),(0,.256,-.181)],.008,silver)
    oval('Riser cover',side*.096,.217,-.406,.049,.032,.103,slate)
oval('Closing flap',0,.214,-.105,.092,.024,.126,slate)
tube('Reserve handle',[(-.045,.206,.025),(0,.202,.045),(.045,.206,.025)],.011,ember)

def rough(x,y,z):
    return noise.fractal((x,y,z),.87,2.15,5)
collection=group('Stone arch')
# Radial tunnel sections. Noise is attenuated at the playable inner edge.
rows=[]
N=144
for j in range(53):
    s=(j-26)/26
    f=min(1,max(0,(abs(s)-.17)/.83))
    row=[]
    for i in range(N):
        a=i*2*pi/N
        c,b=cos(a),sin(a)
        rim=1+.085*sin(3*a)+.051*cos(5*a)+.039*sin(11*a)+.019*cos(23*a)
        x=46*c*rim*(1-f)+f*196*copysign(abs(c)**.64,c)
        y=78*b*rim*(1-f)+f*(154*copysign(abs(b)**.56,b)-19)
        n=rough(x*.042,y*.013,s*1.25)
        x+=f*(14*n+9*sin(7*a))
        y+=f*(17*rough(x*.023,y*.017,s)+13*cos(5*a))
        z=30*max(-1,min(1,s/.17))+copysign(f*(27+20*n)+11*sin(f*pi)*n,s)
        row.append((x,y,z))
    rows.append(row)
grid('Karst bridge',rows,rock)
grid('Forested crest',[rows[0],[(x,y+abs(y)*.023,0) for x,y,z in rows[-1]],rows[-1]],rock)
collection=group('Limestone spire')
rows=[]
for j in range(24):
    t=j/23
    row=[]
    for i in range(28):
        a=2*pi*i/28
        r=(1.25-.51*t+.23*rough(2*cos(a),2*sin(a),t*2.1)+.07*cos(7*a))*(1-.41*(t**16))
        row.append((r*cos(a), t-1+.036*t**3*rough(cos(a),sin(a),.6),r*sin(a)))
    rows.append(row)
grid('Eroded ribs',rows,rock)
grid('Wooded summit',[rows[-1],[(x*.57,y+.016,z*.57) for x,y,z in rows[-1]],[(0,.025,0)]*28],rock)

# A compact indexed stream of evaluated smooth normals and face materials.
# The .blend remains the editable source for all mesh parts.
def export():
    with gzip.GzipFile(filename=str(out/'flight.mesh.gz'),mode='wb',mtime=0) as file:
        file.write(b'SKY1')
        for name in ['Flight suit','Stone arch','Limestone spire']:
            verts, faces=[],[]
            for obj in models[name].objects:
                me=obj.data
                me.calc_loop_triangles()
                offset=len(verts)
                verts.extend(struct.pack('<6f',*v.co,*v.normal) for v in me.vertices)
                for f in me.loop_triangles:
                    mat=me.materials[f.material_index]
                    faces.append(struct.pack('<3I',*(i+offset for i in f.vertices))+materials[mat.name])
            file.write(struct.pack('<II',len(verts),len(faces)))
            file.writelines(verts)
            file.writelines(faces)
            print(name,len(verts),len(faces))

export()

collection=group('Mountain spruce')
loft_rows=[]
for i in range(8):
    r=.155*(1-i/7)+.01
    loft_rows.append([(r*cos(t*pi/4),i*1.39,r*sin(t*pi/4)) for t in range(8)])
grid('Trunk',loft_rows,wood)
verts, faces, mats=[],[],[]
for k in range(25):
    height=1.15+.35*k
    reach=2.47*(1-k/26)**.79
    for b in range(11):
        a=2*pi*(b+rng.random()*.74)/11+k*1.4
        along=Vector((cos(a),0,sin(a)))
        across=Vector((-sin(a),0,cos(a)))
        up=Vector((0,1,0))
        size=reach*rng.uniform(.67,1.18)
        for n in range(19):
            f=n/19
            p=along*(size*f)+up*(height+size*(.48*f*f-.62*f)+rng.uniform(-.07,.07))
            r=.064+(.29-.21*f)*size
            direction=(-1 if n%2 else 1)*across*r*.64+along*r*.5
            for j in range(5):
                q=p+direction*(j/5)
                end=q+direction*.4+up*r*rng.uniform(.23,.9)+across*r*rng.uniform(-.4,.4)
                v=len(verts)
                verts.extend([q-along*.09,q+across*.07+along*.05,end,q-across*.097])
                faces.extend([(v,v+1,v+2),(v,v+2,v+3)])
                mats.extend([rng.randrange(2,5),rng.randrange(0,4)])
mesh('Needle clusters',verts,faces,foliage,mats)
def point(obj,p):
    obj.rotation_euler=(Vector(p)-obj.location).to_track_quat('-Z','Y').to_euler()
def sun():
    light=bpy.data.lights.new('Morning light','SUN')
    light.energy=3.6
    light.angle=.14
    lamp=bpy.data.objects.new('Sun',light)
    scene.collection.objects.link(lamp)
    lamp.location=(6,-4,9)
    point(lamp,(0,0,0))
sun()
scene.world=bpy.data.worlds.new('Daylight')
scene.world.color=(.44,.57,.72)
camera=bpy.data.objects.new('Camera',bpy.data.cameras.new('Camera'))
scene.collection.objects.link(camera)
scene.camera=camera
camera.data.type='ORTHO'
camera.data.ortho_scale=10.56
camera.location=(0,-21,5.)
point(camera,(0,0,5.))
for coll in models.values():
    coll.hide_render=coll!=collection
scene.render.engine='CYCLES'
scene.cycles.samples=5
scene.cycles.max_bounces=1
scene.cycles.use_denoising=False
scene.render.film_transparent=True
scene.render.resolution_x=512
scene.render.resolution_y=1024
scene.render.resolution_percentage=100
scene.render.image_settings.file_format='PNG'
scene.render.image_settings.color_mode='RGBA'
scene.render.filepath=str(out/'spruce.png')
bpy.ops.render.render(write_still=True)
for name,coll in models.items():
    coll.hide_viewport = coll.hide_render = name!='Flight suit'
camera.data.type='PERSP'
camera.data.lens=42
camera.location=(0,-3.26,2.62)
point(camera,(0,0,0))
scene.render.resolution_x=1280
scene.render.resolution_y=800
scene.render.filepath='//pilot.png'
scene.cycles.samples=32
scene.cycles.use_denoising=True
scene.render.film_transparent=False
bpy.ops.wm.save_as_mainfile(filepath=str(root/'art'/'SkyPass.blend'),compress=True)
